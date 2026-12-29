package dragonflyagent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/golem"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/google/uuid"
)

func TestDragonflyConformance(t *testing.T) {
	w := world.Config{ReadOnly: true, RandomTickSpeed: -1}.New()
	defer func() { _ = w.Close() }()
	dir := filepath.Join(t.TempDir(), "mailbox")
	start := func() (golem.Ready, func()) {
		t.Helper()
		a, err := New(dir, w)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- a.Run(ctx) }()
		ready, err := golem.ReadReady(dir)
		if err != nil {
			t.Fatal(err)
		}
		return ready, func() {
			t.Helper()
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Errorf("agent stopped: %v", err)
			}
		}
	}
	ready, stop := start()
	if ready.Adapter == nil || ready.Adapter.ID != "dragonfly" || ready.Adapter.Server.Version != revision {
		t.Fatalf("handshake: %+v", ready)
	}
	call := func(op, player string, args map[string]any, code string) json.RawMessage {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		res, err := golem.Call(ctx, dir, golem.Request{Op: op, Player: player, Args: args})
		if err != nil {
			t.Fatal(err)
		}
		if code == "" && !res.OK || code != "" && (res.OK || res.Failure == nil || res.Failure.Code != code) {
			t.Fatalf("%s: %+v", op, res)
		}
		return res.Result
	}
	call("capabilities", "", nil, "")
	call("subscribe", "", map[string]any{"class": "PlayerJoin"}, "")
	call("subscribe", "", map[string]any{"class": "PlayerChat"}, "")
	call("subscribe", "", map[string]any{"class": "PlayerTeleport"}, "")
	call("subscribe", "", map[string]any{"class": "PlayerQuit"}, "")
	call("spawn", "", map[string]any{"name": "ContractTest"}, "")
	if string(call("isOnline", "ContractTest", nil, "")) != "false" {
		t.Fatal("synthetic player must not report a network connection")
	}
	call("spawn", "", map[string]any{"name": "contracttest"}, "invalid_argument")
	call("teleport", "ContractTest", map[string]any{"x": 12, "y": 80, "z": 14}, "")
	call("teleport", "ContractTest", map[string]any{"x": "bad", "y": 80, "z": 14}, "invalid_argument")
	call("teleport", "ContractTest", map[string]any{"x": nil, "y": 80, "z": 14}, "invalid_argument")
	call("chat", "ContractTest", map[string]any{"message": "local conformance"}, "")
	call("unknown", "", nil, "unsupported_action")
	call("quit", "ContractTest", nil, "")
	var events struct {
		Events []struct {
			Class    string
			Sequence uint64
		}
	}
	if err := json.Unmarshal(call("events", "", nil, ""), &events); err != nil {
		t.Fatal(err)
	}
	if len(events.Events) != 4 || events.Events[0].Class != "PlayerJoin" ||
		events.Events[1].Class != "PlayerTeleport" || events.Events[2].Class != "PlayerChat" || events.Events[3].Class != "PlayerQuit" {
		t.Fatalf("events: %+v", events)
	}
	for i, event := range events.Events {
		if event.Sequence != uint64(i+1) {
			t.Fatalf("event order: %+v", events)
		}
	}
	call("spawn", "", map[string]any{"name": "CleanupTest"}, "")
	stop()
	if _, err := os.Stat(filepath.Join(dir, "ready.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("readiness after stop: %v", err)
	}
	next, stopNext := start()
	if next.Boot == ready.Boot {
		t.Fatal("boot identity reused")
	}
	call("list", "", nil, "")
	// A request retained from an earlier boot must never execute.
	for _, tc := range []struct {
		boot, code string
		cancelled  bool
	}{
		{ready.Boot, "identity_mismatch", false}, {next.Boot, "cancelled", true},
	} {
		id := uuid.NewString()
		msg := envelope{Schema: adapterSchema, AdapterID: adapterID, Boot: tc.boot, TransportID: id,
			Deadline: time.Now().Add(5 * time.Second).UnixMilli(), Request: request{ID: id, Op: "spawn"}}
		raw, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		if tc.cancelled {
			if err := os.WriteFile(filepath.Join(dir, "requests", id+".cancel"), []byte("cancelled"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		tmp := filepath.Join(dir, "requests", id+".tmp")
		if err := os.WriteFile(tmp, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, filepath.Join(dir, "requests", id+".json")); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		for {
			raw, err = os.ReadFile(filepath.Join(dir, "responses", id+".json"))
			if err == nil {
				break
			}
			if !errors.Is(err, os.ErrNotExist) {
				cancel()
				t.Fatal(err)
			}
			select {
			case <-ctx.Done():
				cancel()
				t.Fatal(ctx.Err())
			case <-time.After(25 * time.Millisecond):
			}
		}
		cancel()
		var res golem.Response
		if err := json.Unmarshal(raw, &res); err != nil {
			t.Fatal(err)
		}
		if res.OK || res.Failure == nil || res.Failure.Code != tc.code {
			t.Fatalf("request rejection: %+v", res)
		}
	}
	if string(call("list", "", nil, "")) != "[]" {
		t.Fatal("restart left simulated players behind")
	}
	stopNext()
}
