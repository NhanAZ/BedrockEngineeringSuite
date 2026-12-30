package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sandertv/gophertunnel/minecraft"
)

// Older MCP hosts may consume text content without structuredContent.
func compatibilityCall(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	if args == nil {
		args = map[string]any{}
	}
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || reply.IsError {
		t.Fatalf("%s: %+v, %v", name, reply, err)
	}
	value := reply.StructuredContent
	if value == nil {
		for _, content := range reply.Content {
			data, err := json.Marshal(content)
			if err != nil {
				t.Fatal(err)
			}
			var text struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(data, &text) == nil && text.Text != "" {
				value = json.RawMessage(text.Text)
				break
			}
		}
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil || object == nil {
		t.Fatalf("%s result: %s, %v", name, data, err)
	}
	return object
}

func TestMCPClientCompatibilityWindow(t *testing.T) {
	for _, tc := range []struct {
		name, protocol string
		current        bool
	}{
		{"legacy", "2024-11-05", false},
		{"current", "2025-11-25", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("capture", func(t *testing.T) {
				root := t.TempDir()
				recorder, err := capture.New(root, capture.Options{})
				if err != nil {
					t.Fatal(err)
				}
				_, err = recorder.Record(t.Context(), capture.Record{Event: capture.Event{
					Kind: "packet.decoded", Packet: &capture.PacketInfo{ID: 1, Name: "Fixture"},
				}})
				if err != nil {
					t.Fatal(err)
				}
				if err := recorder.Close("closed", nil); err != nil {
					t.Fatal(err)
				}
				session := startMCPTestVersion(t, tc.protocol, "--capture", root)
				info := compatibilityCall(t, session, "packet_info", nil)
				if info["status"] != "closed" || info["bedrock_profile"] != nil {
					t.Fatalf("unversioned capture: %+v", info)
				}
				page := compatibilityCall(t, session, "packet_find", map[string]any{"limit": 1})
				if page["limit_reached"] != true || page["next_after"] == nil {
					t.Fatalf("page: %+v", page)
				}
			})
			t.Run("simulation", func(t *testing.T) {
				dir := cliTestMailbox(t)
				session := startMCPTestVersion(t, tc.protocol, "--data", dir)
				if got := session.InitializeResult().ProtocolVersion; got != tc.protocol {
					t.Fatalf("negotiated %s, expected %s", got, tc.protocol)
				}
				ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
				defer cancel()
				type outcome struct {
					reply *mcp.CallToolResult
					err   error
				}
				done := make(chan outcome, 1)
				go func() {
					reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "simulate", Arguments: map[string]any{"op": "list"}})
					done <- outcome{reply, err}
				}()
				request := cliNextRequest(t, ctx, dir, map[string]bool{})
				cliReply(t, dir, request, nil)
				got := <-done
				if got.err != nil || got.reply.IsError {
					t.Fatalf("simulate: %+v, %v", got.reply, got.err)
				}
				if tc.current && got.reply.Meta[mcpContractMeta] != mcpContract {
					t.Fatal("current client did not receive contract metadata")
				}
			})
			t.Run("network", func(t *testing.T) {
				listener, err := (minecraft.ListenConfig{AuthenticationDisabled: true}).Listen("raknet", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = listener.Close() }()
				server := make(chan error, 1)
				go func() { server <- serveMCPFixture(listener) }()
				root := filepath.Join(t.TempDir(), "capture")
				session := startMCPTestVersion(t, tc.protocol, "--server", listener.Addr().String(), "--auth", "none", "--capture", root, "--connect-timeout", "5s")
				args := map[string]any{}
				if tc.current {
					args["profile_id"] = bedrockprofile.BundledProfile().ID
				}
				connected := compatibilityCall(t, session, "connect_server", args)
				if connected["spawned"] != true {
					t.Fatalf("connect: %+v", connected)
				}
				compatibilityCall(t, session, "wait_form", nil)
				compatibilityCall(t, session, "select_form", map[string]any{"index": 0})
				compatibilityCall(t, session, "send_chat", map[string]any{"message": "hello"})
				compatibilityCall(t, session, "packet_wait", map[string]any{"kind": "packet.decoded", "name": "Text", "direction": "server_to_client"})
				compatibilityCall(t, session, "quit", nil)
				select {
				case err := <-server:
					if err != nil {
						t.Fatal(err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("fixture server did not stop")
				}
			})
		})
	}
}
