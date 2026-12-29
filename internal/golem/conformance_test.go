package golem

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// waitForFixtureRequest observes the same atomic mailbox boundary as a server.
func waitForFixtureRequest(ctx context.Context, root *os.Root, directory string) (envelope, error) {
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		files, err := filepath.Glob(filepath.Join(directory, "requests", "*.json"))
		if err != nil {
			return envelope{}, err
		}
		if len(files) == 1 {
			data, err := readBounded(root, filepath.Join("requests", filepath.Base(files[0])))
			if err == nil {
				var request envelope
				err = json.Unmarshal(data, &request)
				return request, err
			}
			if !mailboxSharingViolation(err) {
				return envelope{}, err
			}
		}
		select {
		case <-ctx.Done():
			return envelope{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func TestAdapterConformanceDisconnectAndRestart(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(map[bool]string{false: "disconnect", true: "restart"}[restart], func(t *testing.T) {
			dir := mailbox(t)
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = root.Close() }()
			adapter := Adapter{Schema: AdapterSchema, ID: "fixture", Version: "1",
				Server:       Server{Name: "test", Version: "5"},
				Capabilities: Capabilities{PlayerActions: []string{"state"}, SessionActions: []string{"list"}}}
			ready := Ready{Schema: Schema, Boot: "old-boot", Adapter: &adapter}
			data, err := json.Marshal(ready)
			if err != nil {
				t.Fatal(err)
			}
			if err := root.WriteFile("ready.json", data, 0o600); err != nil {
				t.Fatal(err)
			}
			budget := 3 * time.Second
			if !restart {
				budget = time.Second
			}
			ctx, cancel := context.WithTimeout(t.Context(), budget)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, err := Call(ctx, dir, Request{Op: "list"})
				done <- err
			}()
			request, err := waitForFixtureRequest(ctx, root, dir)
			if err != nil {
				t.Fatal(err)
			}
			if request.Schema != AdapterSchema || request.Boot != "old-boot" || request.AdapterID != adapter.ID {
				t.Fatalf("unexpected request: %+v", request)
			}
			if err := root.Remove("ready.json"); err != nil {
				t.Fatal(err)
			}
			if restart {
				ready.Boot = "new-boot"
				data, err := json.Marshal(ready)
				if err != nil {
					t.Fatal(err)
				}
				if err := root.WriteFile("ready.json", data, 0o600); err != nil {
					t.Fatal(err)
				}
				reply := Response{Schema: AdapterSchema, AdapterID: adapter.ID, Boot: ready.Boot,
					TransportID: request.TransportID, ID: request.Request.ID, OK: true}
				data, err = json.Marshal(reply)
				if err != nil {
					t.Fatal(err)
				}
				if err := atomicWrite(root, filepath.Join("responses", request.TransportID+".json"), data); err != nil {
					t.Fatal(err)
				}
			}
			err = <-done
			if restart && (err == nil || err.Error() != "golem response identity mismatch") {
				t.Fatalf("accepted restarted runtime reply: %v", err)
			}
			if !restart && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("disconnect must expire the request: %v", err)
			}
		})
	}
}
