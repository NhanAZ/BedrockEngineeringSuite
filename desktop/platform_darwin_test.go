package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFinderPowerShellPath(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", filepath.Join(root, "empty"))
	bin := filepath.Join(root, "pwsh")
	// #nosec G306 -- Synthetic executable for PATH resolution only.
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	includePowerShellPath([]string{filepath.Join(root, "missing", "pwsh"), bin})
	if got, err := exec.LookPath("pwsh"); err != nil || got != bin {
		t.Fatalf("PowerShell lookup = %q, %v", got, err)
	}
	path := os.Getenv("PATH")
	includePowerShellPath([]string{filepath.Join(root, "other", "pwsh")})
	if os.Getenv("PATH") != path {
		t.Fatal("changed an existing PowerShell search path")
	}
}
