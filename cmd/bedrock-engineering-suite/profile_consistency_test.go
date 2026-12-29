package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sandertv/gophertunnel/minecraft"
)

// The subprocess uses the same CLI entry point and stdio transport as a host.
func TestProfileMCPWorker(t *testing.T) {
	if os.Getenv("BES_PROFILE_TEST_HELPER") != "1" {
		return
	}
	index := slices.Index(os.Args, "--")
	if index < 0 {
		os.Exit(2)
	}
	os.Exit(run(os.Args[index+1:], os.Stdout, os.Stderr))
}

func TestProfileSelectionAcrossInterfaces(t *testing.T) {
	p := bedrockprofile.BundledProfile()
	for _, command := range [][]string{{"run"}, {"golem", "network"}, {"golem", "mcp"}} {
		var out, diag bytes.Buffer
		args := append([]string{"--bedrock-version=unsupported"}, command...)
		if code := run(args, &out, &diag); code != 2 || !strings.Contains(diag.String(), "unsupported Bedrock version") {
			t.Fatalf("%v: code %d, diagnostic %q", command, code, diag.String())
		}
	}
	listener, err := (minecraft.ListenConfig{AuthenticationDisabled: true}).Listen("raknet", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	server := make(chan error, 1)
	go func() { server <- serveMCPFixture(listener) }()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "capture")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	// #nosec G204 -- The executable is this test binary and arguments are fixed fixture values.
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestProfileMCPWorker$", "--", "--bedrock-version="+p.ID,
		"golem", "mcp", "--server", listener.Addr().String(), "--auth", "none", "--capture", root, "--connect-timeout", "5s")
	cmd.Env = append(os.Environ(), "BES_PROFILE_TEST_HELPER=1", runtimeWorkerEnv+"=")
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := cmd.Wait(); err != nil {
			t.Errorf("MCP worker: %v, %s", err, diagnostic.String())
		}
	}()
	client := mcp.NewClient(&mcp.Implementation{Name: "profile-fixture", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.IOTransport{Reader: output, Writer: input}, nil)
	if err != nil {
		t.Fatalf("MCP connect: %v, %s", err, diagnostic.String())
	}
	defer func() { _ = session.Close() }()
	if got := callTool(t, session, "connect_server", map[string]any{"profile_id": p.ID}, false); !strings.Contains(got, p.ID) {
		t.Fatalf("connection did not report selected profile: %s", got)
	}
	callTool(t, session, "wait_form", nil, false)
	callTool(t, session, "select_form", map[string]any{"index": 0}, false)
	callTool(t, session, "send_chat", map[string]any{"message": "hello"}, false)
	callTool(t, session, "packet_wait", map[string]any{"kind": "packet.decoded", "name": "Text", "direction": "server_to_client"}, false)
	callTool(t, session, "quit", nil, false)
	verification, err := capture.Verify(root)
	if err != nil || len(verification.Issues) != 0 {
		t.Fatalf("capture: %v, %v", err, verification.Issues)
	}
	profile, ok := bedrockprofile.ProvenanceFromValues(verification.Manifest.Options.Values)
	if !ok || profile.ProfileID != p.ID || profile.GameVersion != p.GameVersion || profile.Protocol != p.Protocol || profile.RuntimeID != p.RuntimeID {
		t.Fatalf("MCP profile: %+v", profile)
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

func TestPinnedProxyProfile(t *testing.T) {
	listener, err := (minecraft.ListenConfig{AuthenticationDisabled: true}).Listen("raknet", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	server := make(chan error, 1)
	go func() {
		accepted, err := listener.Accept()
		if err != nil {
			server <- err
			return
		}
		defer func() { _ = accepted.Close() }()
		conn, ok := accepted.(*minecraft.Conn)
		if !ok {
			server <- errors.New("unexpected connection type")
			return
		}
		if err := conn.StartGame(minecraft.GameData{WorldName: "profile fixture", EntityUniqueID: 1, EntityRuntimeID: 1}); err == nil {
			server <- errors.New("packs-only unexpectedly spawned")
			return
		}
		server <- nil
	}()
	p := bedrockprofile.BundledProfile()
	root := filepath.Join(t.TempDir(), "capture")
	var out, diag bytes.Buffer
	args := []string{"--bedrock-version=" + p.ID, "run", "--upstream", listener.Addr().String(), "--auth", "none", "--packs-only", "--capture", root, "--connect-timeout", "5s"}
	if code := run(args, &out, &diag); code != 0 {
		t.Fatalf("proxy code %d: %s", code, diag.String())
	}
	select {
	case err := <-server:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fixture did not stop")
	}
	verified, err := capture.Verify(root)
	if err != nil || len(verified.Issues) != 0 {
		t.Fatalf("capture: %v, %v", err, verified.Issues)
	}
	profile, ok := bedrockprofile.ProvenanceFromValues(verified.Manifest.Options.Values)
	if !ok || profile.ProfileID != p.ID || profile.GameVersion != p.GameVersion || profile.Protocol != p.Protocol || profile.RuntimeID != p.RuntimeID {
		t.Fatalf("proxy profile: %+v", profile)
	}
}
