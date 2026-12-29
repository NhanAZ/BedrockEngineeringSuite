package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	agent "github.com/NhanAZ/BedrockEngineeringSuite/api/v1"
	"github.com/sandertv/gophertunnel/minecraft"
)

// Run against the freshly built executable when checking the SDK contract.
func TestAgentSDKNetworkIntegration(t *testing.T) {
	executable := os.Getenv("BES_SDK_INTEGRATION_BINARY")
	if executable == "" {
		t.Skip("suite executable not provided")
	}
	listener, err := (minecraft.ListenConfig{AuthenticationDisabled: true}).Listen("raknet", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	server := make(chan error, 1)
	go func() { server <- serveMCPFixture(listener) }()
	client, err := agent.New(executable)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	index := 0
	responses, err := client.Network(ctx, agent.NetworkOptions{
		Server: listener.Addr().String(), AuthMode: "none",
		Profile: agent.ProfileSelection{CurrentDefault: true}, Capture: filepath.Join(t.TempDir(), "capture"),
	}, []agent.NetworkRequest{
		{Op: agent.WaitForm}, {Op: agent.SelectForm, Index: &index},
		{Op: agent.Chat, Message: "hello"}, {Op: agent.Quit},
	})
	if err != nil || len(responses) != 5 {
		t.Fatalf("responses=%+v error=%v", responses, err)
	}
	select {
	case err := <-server:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
