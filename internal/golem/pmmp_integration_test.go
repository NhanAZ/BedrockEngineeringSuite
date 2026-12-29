package golem

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// This test controls simulated players on an explicitly selected disposable
// PocketMine-MP server. It never runs in the ordinary quality gate.
func TestPinnedPMMPAdapterConformance(t *testing.T) {
	if os.Getenv("BDP_GOLEM_TEST_PMMP") != "1" {
		t.Skip("set BDP_GOLEM_TEST_PMMP=1 and BDP_GOLEM_TEST_DATA for the disposable pinned PMMP server")
	}
	dir := os.Getenv("BDP_GOLEM_TEST_DATA")
	if dir == "" {
		t.Fatal("BDP_GOLEM_TEST_DATA is required")
	}
	ready, err := ReadReady(dir)
	if err != nil || ready.Adapter == nil {
		t.Fatalf("adapter readiness: %+v, %v", ready, err)
	}
	if server := ready.Adapter.Server; server.Name != "PocketMine-MP" || server.Version != "5.44.3" {
		t.Fatalf("expected PocketMine-MP 5.44.3, got %+v", server)
	}
	call := func(request Request) Response {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		reply, err := Call(ctx, dir, request)
		if err != nil {
			t.Fatalf("%s: %v", request.Op, err)
		}
		return reply
	}
	ok := func(request Request) Response {
		t.Helper()
		reply := call(request)
		if !reply.OK {
			t.Fatalf("%s: %+v", request.Op, reply.Failure)
		}
		return reply
	}
	ok(Request{Op: "reset"})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if reply, err := Call(ctx, dir, Request{Op: "reset"}); err != nil || !reply.OK {
			t.Errorf("cleanup reset: %+v, %v", reply, err)
		}
	})
	capabilities := ok(Request{Op: "capabilities"})
	var contract struct {
		ActionSchema string `json:"action_schema"`
		Evidence     string `json:"evidence"`
	}
	if err := json.Unmarshal(capabilities.Result, &contract); err != nil || contract.ActionSchema != ActionSchemaID || contract.Evidence != "server_side_simulation" {
		t.Fatalf("capabilities: %s, %v", capabilities.Result, err)
	}
	ok(Request{Op: "spawn", Args: map[string]any{"name": "ContractTest", "seed": 42}})
	ok(Request{Op: "chat", Player: "ContractTest", Args: map[string]any{"message": "contract fixture"}})
	ok(Request{Op: "inventory", Player: "ContractTest"})
	state := ok(Request{Op: "state", Player: "ContractTest"})
	var player struct {
		Name   string `json:"name"`
		Online bool   `json:"online"`
	}
	if err := json.Unmarshal(state.Result, &player); err != nil || player.Name != "ContractTest" || !player.Online {
		t.Fatalf("player state: %s, %v", state.Result, err)
	}
	ok(Request{Op: "move", Player: "ContractTest", Args: map[string]any{"x": 260, "y": 4, "z": 256, "speed": 1}})
	ok(Request{Op: "stop", Player: "ContractTest"})
	for _, tc := range []struct {
		request Request
		code    string
	}{
		{Request{Op: "notAnAction"}, "unsupported_action"},
		{Request{Op: "chat", Player: "ContractTest", Args: map[string]any{"message": 1}}, "invalid_argument"},
	} {
		reply := call(tc.request)
		if reply.OK || reply.Failure == nil || reply.Failure.Code != tc.code {
			t.Fatalf("%s: expected %s, got %+v", tc.request.Op, tc.code, reply)
		}
	}
	reply := ok(Request{Op: "list"})
	var players []json.RawMessage
	if err := json.Unmarshal(reply.Result, &players); err != nil || len(players) != 1 {
		t.Fatalf("list: %s, %v", reply.Result, err)
	}
	ok(Request{Op: "quit", Player: "ContractTest"})
}
