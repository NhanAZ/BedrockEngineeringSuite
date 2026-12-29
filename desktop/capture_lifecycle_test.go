package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the packaged CLI through the same bridge used by the desktop.
func TestDesktopCaptureLifecycle(t *testing.T) {
	bin := os.Getenv("BDP_DESKTOP_BIN")
	if bin == "" {
		t.Skip("run the platform desktop build script to test packaged executables")
	}
	if !prepareCaptureSmoke(t) {
		return
	}
	d := Desktop{dir: bin}
	root := t.TempDir()
	path := filepath.Join(root, "synthetic capture")
	if err := d.Start(Request{Command: "run", Args: []string{"--auth=none", "--upstream=127.0.0.1:19149", "--listen=127.0.0.1:0", "--capture=" + path}}); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Stop() }()
	s := waitDesktopTask(t, &d, func(s Status) bool { return strings.Contains(s.Log, "Listening on ") || !s.Running })
	if !s.Running {
		t.Fatalf("proxy did not start: %+v", s)
	}
	if err := d.OpenCapture(path, true); err != nil {
		t.Fatal(err)
	}
	d.CloseCapture()
	if err := d.Stop(); err != nil {
		t.Fatal(err)
	}
	s = waitDesktopTask(t, &d, func(s Status) bool { return !s.Running })
	if s.Failure != "" || !strings.Contains(s.Log, "Proxy stopped cleanly.") {
		t.Fatalf("proxy did not close cleanly: %+v", s)
	}
	if err := d.OpenCapture(path, false); err != nil {
		t.Fatal(err)
	}
	d.CloseCapture()
	if err := d.Start(Request{Command: "analyze", Args: []string{path}}); err != nil {
		t.Fatal(err)
	}
	s = waitDesktopTask(t, &d, func(s Status) bool { return !s.Running })
	if s.Failure != "" || !json.Valid([]byte(s.Log)) {
		t.Fatalf("invalid diagnostics: %+v", s)
	}
	output := filepath.Join(root, "capture.bdpcap")
	if err := d.Start(Request{Command: "export", Args: []string{path, output}}); err != nil {
		t.Fatal(err)
	}
	s = waitDesktopTask(t, &d, func(s Status) bool { return !s.Running })
	if s.Failure != "" {
		t.Fatalf("export failed: %+v", s)
	}
	archive, err := zip.OpenReader(output)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if len(archive.File) == 0 {
		t.Fatal("empty export")
	}
}

func waitDesktopTask(t *testing.T, d *Desktop, ready func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if s := d.Status(); ready(s) {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("task timed out: %+v", d.Status())
	return Status{}
}
