package dragonflyagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

const (
	schema        = "bedrockdebugproxy.golem.v1"
	adapterSchema = "bedrockdebugproxy.golem.v2"
	adapterID     = "dragonfly"
	messageLimit  = 1 << 20
	journalLimit  = 64 << 20
)

var transportID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type mailbox struct {
	root          *os.Root
	boot, journal string
	started       time.Time
	tick          atomic.Int64
	mu            sync.Mutex
	sequence      uint64
	failure       error
}

func openMailbox(directory string) (*mailbox, error) {
	if directory == "" {
		return nil, errors.New("a dedicated mailbox directory is required")
	}
	path, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{path, filepath.Join(path, "requests"), filepath.Join(path, "responses")} {
		if err := privateDirectory(dir); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	lock, err := root.OpenFile("agent.lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("lock mailbox: %w", err)
	}
	_ = lock.Close()
	boot := uuid.NewString()
	return &mailbox{root: root, boot: boot, journal: "journal-" + boot + ".jsonl", started: time.Now()}, nil
}

func (b *mailbox) close() {
	_ = b.root.Remove("ready.json")
	_ = b.root.Remove("agent.lock")
	_ = b.root.Close()
}

func (b *mailbox) write(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(data) > messageLimit {
		return errors.New("response exceeds 1 MiB")
	}
	tmp := ".golem-" + uuid.NewString() + ".tmp"
	if err := b.root.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	defer func() { _ = b.root.Remove(tmp) }()
	return b.root.Rename(tmp, name)
}

func (b *mailbox) start(players, sessions []string) error {
	if err := b.record("ready", map[string]string{"server_revision": revision}); err != nil {
		return err
	}
	adapter := map[string]any{"schema": adapterSchema, "id": adapterID, "version": "0.1.0",
		"server":       map[string]string{"name": "Dragonfly", "version": revision},
		"capabilities": map[string]any{"player_actions": players, "session_actions": sessions, "events": true}}
	return b.write("ready.json", map[string]any{"schema": schema, "boot": b.boot, "runtime": "dragonfly-local/0.1.0", "adapter": adapter})
}

func (b *mailbox) record(kind string, data any) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sequence++
	row := map[string]any{"schema": schema, "adapter_schema": adapterSchema, "adapter_id": adapterID,
		"boot": b.boot, "sequence": b.sequence, "time": time.Now().UTC().Format(time.RFC3339Nano),
		"elapsed_nano": fmt.Sprint(time.Since(b.started).Nanoseconds()), "tick": b.tick.Load(), "kind": kind, "data": data}
	raw, err := json.Marshal(row)
	if err != nil {
		return err
	}
	f, err := b.root.OpenFile(b.journal, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size()+int64(len(raw)+1) > journalLimit {
		return errors.New("Golem journal reached its 64 MiB limit")
	}
	_, err = f.Write(append(raw, '\n'))
	return err
}

func (b *mailbox) setFailure(err error) { b.mu.Lock(); defer b.mu.Unlock(); b.failure = err }
func (b *mailbox) getFailure() error    { b.mu.Lock(); defer b.mu.Unlock(); return b.failure }

type envelope struct {
	Schema      string  `json:"schema"`
	AdapterID   string  `json:"adapter_id"`
	Boot        string  `json:"boot"`
	TransportID string  `json:"transport_id"`
	Deadline    int64   `json:"deadline_unix_ms"`
	Request     request `json:"request"`
}

func (b *mailbox) pump(ctx context.Context, execute func(context.Context, request) (any, error)) error {
	if err := b.getFailure(); err != nil {
		return err
	}
	dir, err := b.root.Open("requests")
	if err != nil {
		return err
	}
	entries, err := dir.ReadDir(4097)
	_ = dir.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if len(entries) > 4096 {
		return errors.New("Golem request directory exceeds its 4096-entry limit")
	}
	names := make([]string, 0)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil
	}
	name := names[0]
	id := strings.TrimSuffix(name, ".json")
	claimed := filepath.Join("requests", name+".claimed")
	if !transportID.MatchString(id) {
		return b.root.Rename(filepath.Join("requests", name), filepath.Join("requests", uuid.NewString()+".rejected"))
	}
	if _, err := b.root.Lstat(claimed); err == nil {
		return b.root.Rename(filepath.Join("requests", name), filepath.Join("requests", name+"."+uuid.NewString()+".duplicate"))
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := b.root.Lstat(filepath.Join("responses", id+".json")); err == nil {
		return b.root.Rename(filepath.Join("requests", name), filepath.Join("requests", name+"."+uuid.NewString()+".duplicate"))
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := b.root.Rename(filepath.Join("requests", name), claimed); err != nil {
		return err
	}
	info, err := b.root.Lstat(claimed)
	if err != nil || !info.Mode().IsRegular() || info.Size() > messageLimit {
		return b.record("request.rejected", map[string]string{"reason": "invalid_file", "id": id})
	}
	f, err := b.root.Open(claimed)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(f, messageLimit+1))
	_ = f.Close()
	if err != nil {
		return err
	}
	var msg envelope
	if len(raw) > messageLimit || json.Unmarshal(raw, &msg) != nil || msg.TransportID != id ||
		msg.Request.ID == "" || len(msg.Request.ID) > 32768 || msg.Request.Op == "" {
		return b.record("request.rejected", map[string]string{"reason": "invalid_request", "id": id})
	}
	if err := b.record("request", msg); err != nil {
		return err
	}
	response := map[string]any{"schema": adapterSchema, "adapter_id": adapterID, "boot": b.boot,
		"transport_id": id, "id": msg.Request.ID, "tick": b.tick.Load()}
	var result any
	var actionErr error
	now := time.Now().UnixMilli()
	switch {
	case msg.Schema != adapterSchema || msg.AdapterID != adapterID || msg.Boot != b.boot:
		actionErr = &actionError{"identity_mismatch", "Request belongs to another boot or adapter"}
	case msg.Deadline <= now:
		actionErr = &actionError{"deadline_exceeded", "Request deadline expired"}
	case msg.Deadline > now+600000:
		actionErr = invalid("Deadline exceeds ten minutes")
	default:
		if _, err := b.root.Lstat(filepath.Join("requests", id+".cancel")); err == nil {
			actionErr = &actionError{"cancelled", "Request cancelled"}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		} else {
			actionCtx, cancel := context.WithDeadline(ctx, time.UnixMilli(msg.Deadline))
			result, actionErr = execute(actionCtx, msg.Request)
			cancel()
		}
	}
	response["tick"] = b.tick.Load()
	if actionErr != nil {
		code := "internal_error"
		var failure *actionError
		if errors.As(actionErr, &failure) {
			code = failure.code
		}
		if errors.Is(actionErr, context.DeadlineExceeded) {
			code = "deadline_exceeded"
		}
		if errors.Is(actionErr, context.Canceled) {
			code = "cancelled"
		}
		response["ok"], response["error"] = false, actionErr.Error()
		response["failure"] = map[string]string{"code": code, "message": actionErr.Error()}
	} else {
		response["ok"], response["result"] = true, result
	}
	if err := b.record("response", response); err != nil {
		return err
	}
	return b.write(filepath.Join("responses", id+".json"), response)
}
