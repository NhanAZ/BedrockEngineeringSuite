package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestCaptureInterfaceUsage(t *testing.T) {
	for _, args := range [][]string{
		{"capture-interface"},
		{"capture-interface", "--list", "--interface", "eth0"},
		{"capture-interface", "--interface", "eth0"},
		{"capture-interface", "--capture", "new"},
	} {
		var out, diagnostic bytes.Buffer
		if code := run(args, &out, &diagnostic); code != 2 || out.Len() != 0 || diagnostic.Len() == 0 {
			t.Fatalf("%v returned %d", args, code)
		}
	}
	var out, diagnostic bytes.Buffer
	missing := filepath.Join(t.TempDir(), "missing-dumpcap")
	if code := run([]string{"capture-interface", "--list", "--dumpcap", missing}, &out, &diagnostic); code != 1 || out.Len() != 0 {
		t.Fatalf("missing backend returned %d", code)
	}
}
