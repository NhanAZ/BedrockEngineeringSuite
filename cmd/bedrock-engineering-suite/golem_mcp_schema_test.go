package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPContractDiscoveryAndProfile(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "new-capture")
	session := startMCPTest(t, "--server", "127.0.0.1:1", "--auth", "none", "--capture", capture)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range tools.Tools {
		if tool.Meta[mcpContractMeta] != mcpContract || tool.OutputSchema == nil {
			t.Errorf("%s lacks a versioned output contract", tool.Name)
		}
		if tool.Name == "connect_server" {
			found = true
			if tool.Meta[mcpProfileMeta] == nil {
				t.Error("connection tool lacks profile metadata")
			}
		}
	}
	if !found {
		t.Fatal("missing connection tool")
	}
	raw := callTool(t, session, "agent_contract", nil, false)
	var contract struct {
		Schema  string `json:"schema"`
		Mode    string `json:"mode"`
		Profile struct {
			ID string `json:"profile_id"`
		} `json:"bedrock_profile"`
	}
	if err := json.Unmarshal([]byte(raw), &contract); err != nil || contract.Schema != mcpContract ||
		contract.Mode != "network" || contract.Profile.ID != currentProfileProvenance().ProfileID {
		t.Fatalf("contract=%s, %v", raw, err)
	}
	result := callTool(t, session, "connect_server", map[string]any{"profile_id": "unsupported-profile"}, true)
	if !strings.Contains(result, "does not match running profile") {
		t.Fatalf("profile mismatch: %s", result)
	}
	if _, err := os.Stat(capture); !os.IsNotExist(err) {
		t.Fatal("profile mismatch created a capture")
	}
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "agent_contract", Arguments: map[string]any{}})
	if err != nil || reply.Meta[mcpContractMeta] != mcpContract {
		t.Fatalf("result metadata: %+v, %v", reply, err)
	}
}
