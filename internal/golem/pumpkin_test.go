package golem

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestPinnedPumpkinConformance exercises the published Windows server with the
// built WASM adapter. Player actions require an online player and are covered
// separately by the adapter's synthetic tests.
func TestPinnedPumpkinConformance(t *testing.T) {
	server := os.Getenv("BDP_GOLEM_TEST_PUMPKIN_SERVER")
	plugin := os.Getenv("BDP_GOLEM_TEST_PUMPKIN_PLUGIN")
	if server == "" || plugin == "" {
		t.Skip("set the pinned Pumpkin server and plugin paths to run")
	}
	if runtime.GOOS != "windows" {
		t.Skip("the verified release artifact is Windows x64")
	}
	f, err := os.Open(server) // #nosec G703 -- operator-selected local test executable, checked against the release hash.
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.New()
	_, err = io.Copy(hash, f)
	_ = f.Close()
	if err != nil || hex.EncodeToString(hash.Sum(nil)) != "092e9b125b565419c14ed9e207eb96dfe73f259f34e47bdca14d68bc29256d26" {
		t.Fatalf("unexpected Pumpkin release hash: %x (%v)", hash.Sum(nil), err)
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	// #nosec G204 G702 -- the operator-selected executable was checked against the release hash.
	init := exec.CommandContext(ctx, server, "--init-settings")
	init.Dir = dir
	if out, err := init.CombinedOutput(); err != nil {
		t.Fatalf("initialize: %v: %s", err, out)
	}
	configPath := filepath.Join(dir, "pumpkin.toml")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	config := string(raw)
	replace := func(old, new string) {
		t.Helper()
		if !strings.Contains(config, old) {
			t.Fatalf("missing generated setting %q", old)
		}
		config = strings.Replace(config, old, new, 1)
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		t.Fatal("expected a TCP address")
	}
	port := address.Port
	_ = listener.Close()
	replace(`address = "0.0.0.0:19132"`, fmt.Sprintf(`address = "127.0.0.1:%d"`, port))
	for _, pattern := range []string{
		`(\[networking\.java\]\s*enabled = )true`,
		`(\[networking\.bedrock\][\s\S]*?online_mode = )true`,
		`(\[networking\.bedrock\.authentication\]\s*enabled = )true`,
		`(\[update_checker\]\s*enabled = )true`,
		`(\[telemetry\]\s*enabled = )true`,
		`(\[commands\][\s\S]*?use_tty = )true`,
	} {
		re := regexp.MustCompile(pattern)
		if !re.MatchString(config) {
			t.Fatalf("missing generated setting %s", pattern)
		}
		config = re.ReplaceAllString(config, "${1}false")
	}
	replace("[plugins.overrides]", "[plugins.overrides.GolemAgent]\nallowed_permissions = [\"fs.read.data\", \"fs.write.data\"]\nloopback_only = true")
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil { // #nosec G703 -- fixed file in the disposable test directory.
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	wasm, err := os.ReadFile(plugin) // #nosec G703 -- explicit operator-selected local test plugin.
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugins", "GolemAgent.wasm"), wasm, 0o600); err != nil { // #nosec G703 -- fixed file in the disposable test directory.
		t.Fatal(err)
	}
	mailbox := filepath.Join(dir, "plugins", "data", "GolemAgent", "mailbox")
	start := func() (Ready, func()) {
		t.Helper()
		log, err := os.Create(filepath.Join(dir, "server.log"))
		if err != nil {
			t.Fatal(err)
		}
		// #nosec G204 G702 -- the operator-selected executable was checked against the release hash.
		cmd := exec.CommandContext(ctx, server)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "RAYON_NUM_THREADS=2", "TOKIO_WORKER_THREADS=2")
		cmd.Stdout, cmd.Stderr = log, log
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		stop := func() {
			t.Helper()
			_, _ = io.WriteString(stdin, "stop\n")
			_ = stdin.Close()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("server stop: %v", err)
				}
			case <-time.After(20 * time.Second):
				_ = cmd.Process.Kill()
				<-done
				t.Error("server did not stop")
			}
			_ = log.Close()
		}
		for {
			if ready, err := ReadReady(mailbox); err == nil && ready.Adapter != nil {
				return ready, stop
			}
			select {
			case err := <-done:
				_ = log.Close()
				t.Fatalf("server exited before readiness: %v", err)
			case <-ctx.Done():
				stop()
				t.Fatal(ctx.Err())
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	call := func(req Request, code string) Response {
		t.Helper()
		c, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		res, err := Call(c, mailbox, req)
		if err != nil {
			t.Fatal(err)
		}
		if code == "" && !res.OK || code != "" && (res.OK || res.Failure == nil || res.Failure.Code != code) {
			t.Fatalf("unexpected response: %+v", res)
		}
		return res
	}
	ready, stop := start()
	stopped := false
	defer func() {
		if !stopped {
			stop()
		}
	}()
	if ready.Adapter.ID != "pumpkin" || ready.Adapter.Server.Version != "0.3.1+26.4.1-26.70" {
		t.Fatalf("handshake: %+v", ready)
	}
	call(Request{Op: "capabilities"}, "")
	call(Request{Op: "list"}, "")
	call(Request{Op: "subscribe", Args: map[string]any{"class": "PlayerJoinEvent"}}, "")
	call(Request{Op: "events"}, "")
	call(Request{Op: "spawn"}, "unsupported_action")
	call(Request{Op: "teleport", Player: "Missing", Args: map[string]any{"x": "bad", "y": 1, "z": 2}}, "invalid_argument")
	stop()
	stopped = true
	if _, err := os.Stat(filepath.Join(mailbox, "ready.json")); !os.IsNotExist(err) {
		t.Fatalf("readiness retained after stop: %v", err)
	}
	next, stopNext := start()
	defer stopNext()
	if next.Boot == ready.Boot {
		t.Fatal("boot identity reused")
	}
	for _, tc := range []struct {
		boot, code string
		cancelled  bool
	}{
		{ready.Boot, "identity_mismatch", false}, {next.Boot, "cancelled", true},
	} {
		id := uuid.NewString()
		msg := envelope{Schema: AdapterSchema, AdapterID: "pumpkin", Boot: tc.boot, TransportID: id,
			Deadline: time.Now().Add(15 * time.Second).UnixMilli(), Request: Request{ID: id, Op: "list"}}
		data, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		if tc.cancelled {
			if err := os.WriteFile(filepath.Join(mailbox, "requests", id+".cancel"), []byte("cancelled"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		tmp := filepath.Join(mailbox, "requests", id+".tmp")
		if err := os.WriteFile(tmp, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, filepath.Join(mailbox, "requests", id+".json")); err != nil {
			t.Fatal(err)
		}
		for {
			data, err = os.ReadFile(filepath.Join(mailbox, "responses", id+".json"))
			if err == nil {
				break
			}
			if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(50 * time.Millisecond):
			}
		}
		var res Response
		if err := json.Unmarshal(data, &res); err != nil {
			t.Fatal(err)
		}
		if res.OK || res.Failure == nil || res.Failure.Code != tc.code {
			t.Fatalf("rejection: %+v", res)
		}
	}
	journal, err := os.Open(filepath.Join(mailbox, "journal-"+ready.Boot+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = journal.Close() }()
	dec := json.NewDecoder(journal)
	var sequence uint64
	for {
		var event AdapterEvent
		if err := dec.Decode(&event); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		sequence++
		if event.Sequence != sequence || event.Boot != ready.Boot || event.AdapterID != "pumpkin" || event.AdapterSchema != AdapterSchema {
			t.Fatalf("invalid journal row: %+v", event)
		}
	}
	if sequence < 13 {
		t.Fatalf("incomplete journal: %d", sequence)
	}
}
