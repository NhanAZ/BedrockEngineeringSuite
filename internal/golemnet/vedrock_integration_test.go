package golemnet

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/experience"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// TestVedrockNetwork runs only the operator-built, loopback-only fixture.
// It cannot establish server-side GolemAgent action support.
func TestVedrockNetwork(t *testing.T) {
	executable := os.Getenv("BES_VEDROCK_TEST_EXECUTABLE")
	if executable == "" {
		t.Skip("set BES_VEDROCK_TEST_EXECUTABLE to the isolated Vedrock fixture")
	}
	if !filepath.IsAbs(executable) {
		t.Fatal("BES_VEDROCK_TEST_EXECUTABLE must be an absolute path")
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, splitErr := net.SplitHostPort(listener.Addr().String())
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if splitErr != nil {
		t.Fatal(splitErr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	// #nosec G204 G702 -- The opt-in test explicitly selects a trusted local fixture.
	cmd := exec.CommandContext(ctx, executable, port)
	cmd.Dir = t.TempDir()
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = fmt.Fprintln(stdin, "stop")
		_ = stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("stop Vedrock fixture: %v", err)
		}
	})
	ready := make(chan bool, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) == "VEDROCK_FIXTURE_READY" {
				ready <- true
				// Continue draining stdout while the server runs.
				for scanner.Scan() {
				}
				return
			}
		}
		ready <- false
	}()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("Vedrock fixture exited before readiness")
		}
	case <-ctx.Done():
		t.Fatal("Vedrock fixture readiness timed out")
	}
	packets := make(map[uint32]int)
	var mu sync.Mutex
	client, err := New(Config{
		Address:   "http://" + net.JoinHostPort("127.0.0.1", port),
		Transport: "nethernet", Network: experience.NewLocalNetherNetNetwork(),
		Identity:       login.IdentityData{Identity: uuid.NewString(), DisplayName: "BDPGolem"},
		ConnectTimeout: 60 * time.Second,
		PacketObserver: func(_ *minecraft.Conn, _ int, header packet.Header, _ []byte, _, _ net.Addr) {
			mu.Lock()
			packets[header.PacketID]++
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if err := client.Start(ctx); err != nil {
		t.Fatalf("start Golem client: %v", err)
	}
	report := client.Snapshot()
	if !report.Spawned || report.Authenticated {
		t.Fatalf("spawn=%t authenticated=%t, want an offline fixture spawn", report.Spawned, report.Authenticated)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, id := range []uint32{packet.IDLogin, packet.IDPlayStatus, packet.IDResourcePacksInfo,
		packet.IDResourcePackClientResponse, packet.IDResourcePackStack, packet.IDStartGame} {
		if packets[id] == 0 {
			t.Errorf("expected packet ID %d was not observed", id)
		}
	}
	t.Logf("spawn observed, packs=%d, login and pack packet counts=%v", report.ResourcePacks, packets)
}
