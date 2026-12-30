package main

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestSignRuntimeRejectsUnreviewedProfiles(t *testing.T) {
	revision := strings.Repeat("a", 40)
	for _, tc := range []struct {
		version  string
		protocol int
		decoder  string
	}{
		{"1.26.50", 2193, revision},
		{"1.26.62", 2259, revision},
		{"1.26.66", 2225, revision},
	} {
		if err := signRuntime("missing.exe", tc.version, tc.protocol, tc.decoder, revision, "missing.pem"); err == nil || !strings.Contains(err.Error(), "unsupported profile") {
			t.Fatalf("signRuntime(%s, %d) = %v", tc.version, tc.protocol, err)
		}
	}
}

func TestBuildSettings(t *testing.T) {
	info := &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "abc"},
		{Key: "vcs.modified", Value: "false"},
	}}
	settings := buildSettings(info)
	if settings["vcs.revision"] != "abc" || settings["vcs.modified"] != "false" {
		t.Fatalf("unexpected settings: %v", settings)
	}
}
