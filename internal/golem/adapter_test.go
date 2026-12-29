package golem

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAdapterHandshakeAndReplies(t *testing.T) {
	for _, mode := range []string{"success", "failure", "wrong-adapter", "missing-failure"} {
		t.Run(mode, func(t *testing.T) {
			dir := mailbox(t)
			adapter := Adapter{Schema: AdapterSchema, ID: "fixture", Version: "1", Server: Server{Name: "test", Version: "5"},
				Capabilities: Capabilities{PlayerActions: []string{"spawn"}, SessionActions: []string{"capabilities"}, Events: true}}
			ready := Ready{Schema: Schema, Boot: "test-boot", Runtime: "fixture", Adapter: &adapter}
			data, err := json.Marshal(ready)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "ready.json"), data, 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadReady(dir)
			if err != nil || got.Adapter == nil || got.Adapter.Server.Version != "5" {
				t.Fatalf("handshake: %+v, %v", got, err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				root, err := os.OpenRoot(dir)
				if err != nil {
					done <- err
					return
				}
				defer func() { _ = root.Close() }()
				ticker := time.NewTicker(time.Millisecond)
				defer ticker.Stop()
				for {
					files, err := filepath.Glob(filepath.Join(dir, "requests", "*.json"))
					if err != nil {
						done <- err
						return
					}
					if len(files) == 1 {
						data, err := readBounded(root, filepath.Join("requests", filepath.Base(files[0])))
						if mailboxSharingViolation(err) {
							time.Sleep(time.Millisecond)
							continue
						}
						var request envelope
						if err == nil {
							err = json.Unmarshal(data, &request)
						}
						if err != nil {
							done <- err
							return
						}
						if request.Schema != AdapterSchema || request.AdapterID != adapter.ID {
							done <- os.ErrInvalid
							return
						}
						reply := Response{Schema: AdapterSchema, AdapterID: adapter.ID, Boot: request.Boot, TransportID: request.TransportID, ID: request.Request.ID, OK: true, Result: json.RawMessage(`{"ok":true}`)}
						switch mode {
						case "failure":
							reply.OK, reply.Result, reply.Failure = false, nil, &Failure{Code: "unsupported_action", Message: "unsupported"}
						case "wrong-adapter":
							reply.AdapterID = "other"
						case "missing-failure":
							reply.OK, reply.Result = false, nil
						}
						data, err = json.Marshal(reply)
						if err == nil {
							err = atomicWrite(root, filepath.Join("responses", request.TransportID+".json"), data)
						}
						done <- err
						return
					}
					select {
					case <-ctx.Done():
						done <- ctx.Err()
						return
					case <-ticker.C:
					}
				}
			}()
			reply, err := Call(ctx, dir, Request{ID: "step", Op: "spawn"})
			if workerErr := <-done; workerErr != nil {
				t.Fatal(workerErr)
			}
			switch mode {
			case "success":
				if err != nil || !reply.OK {
					t.Fatalf("reply: %+v, %v", reply, err)
				}
			case "failure":
				if err != nil || reply.OK || reply.Failure == nil || reply.Failure.Code != "unsupported_action" {
					t.Fatalf("reply: %+v, %v", reply, err)
				}
			default:
				if err == nil {
					t.Fatalf("invalid reply accepted: %+v", reply)
				}
			}
		})
	}
}

func TestRejectInvalidAdapterHandshake(t *testing.T) {
	for _, adapter := range []*Adapter{{Schema: "future"}, {Schema: AdapterSchema, ID: "fixture", Version: "1", Server: Server{Name: "test", Version: "1"}}} {
		ready := Ready{Schema: Schema, Boot: "boot", Adapter: adapter}
		if err := ready.Validate(); err == nil || !strings.Contains(err.Error(), "handshake") {
			t.Fatalf("accepted %+v", ready)
		}
	}
}
