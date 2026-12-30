package typescript_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	listener "github.com/NhanAZ/BedrockEngineeringSuite/api/listener/v1"
	session "github.com/NhanAZ/BedrockEngineeringSuite/api/session/v1"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft"
)

func TestTypeScriptSDK(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js 24 is required for TypeScript SDK tests")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	// #nosec G204 G702 -- Query the installed Node.js version with fixed arguments.
	version, err := exec.CommandContext(ctx, node, "-p", "process.versions.node.split('.')[0]").Output()
	major, parseErr := strconv.Atoi(strings.TrimSpace(string(version)))
	if err != nil || parseErr != nil || major < 24 {
		t.Skip("Node.js 24 is required for TypeScript SDK tests")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "suite.exe")
	// #nosec G204 G702 -- Build the fixed repository command in a test directory.
	build := exec.CommandContext(ctx, "go", "build", "-o", exe, "./cmd/bedrock-engineering-suite")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	closed, live := t.TempDir(), t.TempDir()
	for _, dir := range []string{closed, live} {
		r, err := capture.New(dir, capture.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for range 3 {
			if _, err := r.Record(ctx, capture.Record{Event: capture.Event{Kind: "packet.decoded", Packet: &capture.PacketInfo{ID: 1, Name: "Fixture"}}}); err != nil {
				t.Fatal(err)
			}
		}
		if dir == closed {
			if err := r.Close("closed", nil); err != nil {
				t.Fatal(err)
			}
		} else {
			defer func() { _ = r.Close("closed", nil) }()
		}
	}
	profile := session.Profiles()[0].ID
	l, err := listener.Listen(ctx, listener.Options{ProfileID: profile, Address: "127.0.0.1:0", AllowOffline: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	server := make(chan error, 1)
	go func() {
		for range 2 {
			s, err := l.Accept(ctx)
			if err != nil {
				server <- err
				cancel()
				return
			}
			err = s.Connection().StartGameContext(ctx, minecraft.GameData{WorldName: "Fixture", EntityUniqueID: 1, EntityRuntimeID: 1})
			if err != nil {
				_ = s.Close()
				// The CLI may quit after observing spawn while the server is
				// still completing its handshake. Accept the next client.
				if errors.Is(err, context.Canceled) && ctx.Err() == nil {
					continue
				}
				server <- err
				cancel()
				return
			}
			select {
			case <-s.Connection().Context().Done():
			case <-ctx.Done():
			}
			_ = s.Close()
		}
		server <- nil
	}()
	// #nosec G204 G702 -- Run the fixed checked-in test with test-owned paths.
	cmd := exec.CommandContext(ctx, node, "--test", "sdk/typescript/test/sdk.test.ts")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "BES_SDK_TEST_SUITE="+exe, "BES_SDK_TEST_CAPTURE="+closed, "BES_SDK_TEST_LIVE="+live,
		"BES_SDK_TEST_SERVER="+l.Addr().String(), "BES_SDK_TEST_PROFILE="+profile, "BES_SDK_TEST_NETWORK_DIR="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		select {
		case serverErr := <-server:
			t.Fatalf("SDK fixture: %v; client: %v: %s", serverErr, err, out)
		default:
		}
		t.Fatalf("SDK tests: %v: %s", err, out)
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
