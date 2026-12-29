package main

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The Windows interrupt adapter attaches to the child's private console.
func prepareCaptureSmoke(t *testing.T) bool {
	t.Helper()
	if os.Getenv("BDP_CAPTURE_DETACHED_TEST") == "1" {
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
	defer cancel()
	// #nosec G204 -- Launch only the current test executable with a fixed selector.
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestDesktopCaptureLifecycle$")
	cmd.Env = append(os.Environ(), "BDP_CAPTURE_DETACHED_TEST=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("detached capture smoke: %v: %s", err, output)
	}
	return false
}
