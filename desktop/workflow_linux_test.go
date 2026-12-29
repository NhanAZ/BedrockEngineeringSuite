package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/appdata"
)

// The subprocess uses synthetic sign-in output and never contacts a service.
func TestLinuxTaskHelper(t *testing.T) {
	if os.Getenv("BDP_LINUX_TASK_HELPER") != "1" {
		return
	}
	args := os.Args
	for i, arg := range args {
		if arg != "--" || i+1 >= len(args) {
			continue
		}
		switch args[i+1] {
		case "login":
			fmt.Println("Synthetic device sign-in instructions")
			os.Exit(0)
		case "golem":
			interrupts := make(chan os.Signal, 1)
			signal.Notify(interrupts, syscall.SIGINT)
			go func() {
				if line, err := bufio.NewReader(os.Stdin).ReadString('\n'); err == nil && line == "synthetic input\n" {
					fmt.Println("Synthetic input received")
				}
			}()
			fmt.Println("Synthetic task ready")
			<-interrupts
			fmt.Println("Synthetic task closed cleanly")
			os.Exit(0)
		}
	}
	os.Exit(1)
}

func TestLinuxNativeWorkflow(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	config, err := appdata.Path()
	if err != nil || config != filepath.Join(root, "config", "BedrockEngineeringSuite") {
		t.Fatalf("user configuration path %q: %v", config, err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BDP_LINUX_TASK_HELPER", "1")
	t.Setenv("BDP_LINUX_TEST_EXE", self)
	// #nosec G306 -- This private test helper must be executable.
	if err := os.WriteFile(filepath.Join(root, "bedrock-engineering-suite"), []byte("#!/bin/sh\nexec \"$BDP_LINUX_TEST_EXE\" -test.run=^TestLinuxTaskHelper$ -- \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	d := Desktop{dir: root}
	if _, err := d.Pick("invalid", ""); err == nil {
		t.Fatal("accepted unknown dialog")
	}
	if err := d.Start(Request{Command: "login", Args: []string{"--", "test account"}}); err != nil {
		t.Fatal(err)
	}
	if s := waitLinuxTask(t, &d, func(s Status) bool { return !s.Running }); s.Failure != "" || !strings.Contains(s.Log, "device sign-in instructions") {
		t.Fatalf("sign-in handoff: %+v", s)
	}
	if err := d.Start(Request{Command: "golem mcp"}); err != nil {
		t.Fatal(err)
	}
	waitLinuxTask(t, &d, func(s Status) bool { return strings.Contains(s.Log, "Synthetic task ready") })
	defer func() { _ = d.Stop() }()
	if err := d.Send("synthetic input"); err != nil {
		t.Fatal(err)
	}
	waitLinuxTask(t, &d, func(s Status) bool { return strings.Contains(s.Log, "Synthetic input received") })
	if err := d.Stop(); err != nil {
		t.Fatal(err)
	}
	if s := waitLinuxTask(t, &d, func(s Status) bool { return !s.Running }); s.Failure != "" || !bytes.Contains([]byte(s.Log), []byte("closed cleanly")) {
		t.Fatalf("graceful shutdown: %+v", s)
	}
	if err := d.Send("after shutdown"); err == nil {
		t.Fatal("accepted input after shutdown")
	}
	from, to := filepath.Join(root, "partial"), filepath.Join(root, "result")
	for _, path := range []string{from, to} {
		if err := os.WriteFile(path, []byte(path), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := publish(from, to); err == nil {
		t.Fatal("overwrote existing output")
	}
	if err := os.Remove(to); err != nil {
		t.Fatal(err)
	}
	if err := publish(from, to); err != nil {
		t.Fatal(err)
	}
}

func waitLinuxTask(t *testing.T, d *Desktop, ready func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if s := d.Status(); ready(s) {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("task timed out: %+v", d.Status())
	return Status{}
}
