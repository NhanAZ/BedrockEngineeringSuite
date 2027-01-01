package bds

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func processFixture(t *testing.T) Instance {
	t.Helper()
	if runtime.GOARCH != "amd64" || runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("BDS process tests require Windows or Linux amd64")
	}
	exe := "bedrock_server"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	data := testArchive(t, archiveEntry{exe, "synthetic executable", 0o755},
		archiveEntry{"server.properties", "online-mode=true\n", 0o644})
	build := fixtureBuild(Platform(runtime.GOOS), Stable)
	build.ExpectedSize = int64(len(data))
	installed, err := install(t.Context(), t.TempDir(), build, archiveClient(data, 200))
	if err != nil {
		t.Fatal(err)
	}
	instance, err := CreateInstance(t.Context(), t.TempDir(), "test", installed.Directory)
	if err != nil {
		t.Fatal(err)
	}
	return instance
}

func TestBDSProcessHelper(t *testing.T) {
	mode := os.Getenv("BES_BDS_PROCESS_HELPER")
	if mode == "" {
		return
	}
	switch mode {
	case "fail":
		os.Exit(2)
	case "hang":
		time.Sleep(time.Minute)
	case "ignore":
		fmt.Print("Server started.")
		time.Sleep(time.Minute)
	case "ready":
		fmt.Print("Server sta")
		fmt.Println("rted.")
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			if scanner.Text() == "stop" {
				fmt.Println("Server stopped.")
				break
			}
			fmt.Println("Received:", scanner.Text())
		}
	}
	os.Exit(0)
}

func helperCommand(t *testing.T, mode string) func(string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return func(string) *exec.Cmd {
		// #nosec G204 -- This invokes the current test binary with a fixed test name.
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestBDSProcessHelper$")
		cmd.Env = append(os.Environ(), "BES_BDS_PROCESS_HELPER="+mode)
		return cmd
	}
}

func requireLifecycleCode(t *testing.T, err error, code string) {
	t.Helper()
	var failure *LifecycleError
	if !errors.As(err, &failure) || failure.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestProcessStartStopAndLog(t *testing.T) {
	instance := processFixture(t)
	p, err := start(t.Context(), instance.Directory, 5*time.Second, time.Second, helperCommand(t, "ready"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop(context.Background()) })
	if _, err := start(t.Context(), instance.Directory, time.Second, time.Second, helperCommand(t, "ready")); err == nil {
		t.Fatal("duplicate start succeeded")
	} else {
		requireLifecycleCode(t, err, "instance_locked")
	}
	if err := p.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := p.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	log, truncated, err := LogTail(instance.Directory, 15)
	if err != nil || !truncated || !strings.Contains(string(log), "stopped") {
		t.Fatalf("log: %q %v %v", log, truncated, err)
	}
}

func TestOwnedGameTestCommand(t *testing.T) {
	instance := processFixture(t)
	p, err := start(t.Context(), instance.Directory, 5*time.Second, time.Second, helperCommand(t, "ready"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop(context.Background()) })
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	manager.processes["test"] = p
	requireLifecycleCode(t, manager.GameTestCommand(t.Context(), "external", "gametest run test"), "not_owned")
	for _, command := range []string{"stop", "gametest", "gametest run test\nstop", "gametest run " + strings.Repeat("x", 1024)} {
		requireLifecycleCode(t, manager.GameTestCommand(t.Context(), "test", command), "invalid_command")
	}
	if err := manager.GameTestCommand(t.Context(), "test", "gametest run test"); err != nil {
		t.Fatal(err)
	}
	if err := manager.Stop(t.Context(), "test"); err != nil {
		t.Fatal(err)
	}
	log, _, err := LogTail(instance.Directory, 1024)
	if err != nil || !strings.Contains(string(log), "Received: gametest run test") {
		t.Fatalf("log %q: %v", log, err)
	}
}

func TestGameTestBlockedPipeDoesNotPreventShutdown(t *testing.T) {
	instance := processFixture(t)
	p, err := start(t.Context(), instance.Directory, 5*time.Second, time.Second, helperCommand(t, "ignore"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop(context.Background()) })
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	command := "gametest run " + strings.Repeat("x", 900)
	for {
		err = p.GameTestCommand(ctx, command)
		if err != nil {
			break
		}
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline, got %v", err)
	}
	requireLifecycleCode(t, p.stop(t.Context(), 100*time.Millisecond), "forced_termination")
}

func TestProcessFailureTimeoutAndForcedStop(t *testing.T) {
	instance := processFixture(t)
	for _, tc := range []struct{ mode, code string }{{"fail", "exited_before_ready"}, {"hang", "startup_timeout"}} {
		t.Run(tc.mode, func(t *testing.T) {
			_, err := start(t.Context(), instance.Directory, 200*time.Millisecond, 100*time.Millisecond, helperCommand(t, tc.mode))
			requireLifecycleCode(t, err, tc.code)
		})
	}
	p, err := start(t.Context(), instance.Directory, 5*time.Second, 100*time.Millisecond, helperCommand(t, "ignore"))
	if err != nil {
		t.Fatal(err)
	}
	requireLifecycleCode(t, p.stop(t.Context(), 100*time.Millisecond), "forced_termination")
}

func TestProcessRejectsOccupiedPortAndCancelledStart(t *testing.T) {
	instance := processFixture(t)
	listener, err := (&net.ListenConfig{}).ListenPacket(t.Context(), "udp4", fmt.Sprintf("127.0.0.1:%d", instance.IPv4Port))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	process, err := start(t.Context(), instance.Directory, time.Second, time.Second, helperCommand(t, "ready"))
	if process != nil {
		_ = process.Stop(context.Background())
	}
	requireLifecycleCode(t, err, "port_unavailable")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = start(ctx, instance.Directory, time.Second, time.Second, helperCommand(t, "ready"))
	requireLifecycleCode(t, err, "cancelled")
}

func TestProcessRejectsOccupiedTCPSignalingPort(t *testing.T) {
	instance := processFixture(t)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", fmt.Sprintf("127.0.0.1:%d", instance.IPv4Port))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	process, err := start(t.Context(), instance.Directory, time.Second, time.Second, helperCommand(t, "ready"))
	if process != nil {
		_ = process.Stop(context.Background())
		t.Fatal("started with occupied TCP signaling port")
	}
	requireLifecycleCode(t, err, "port_unavailable")
}
