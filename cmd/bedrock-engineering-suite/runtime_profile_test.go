package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
)

func TestRuntimeProfileDescription(t *testing.T) {
	p := bedrockprofile.BundledProfile()
	got := runtimeProfileDescription(p)
	if !strings.Contains(got, p.GameVersion) || !strings.Contains(got, p.ID) {
		t.Fatalf("incomplete worker identity %q", got)
	}
}

func TestCurrentProfileProvenance(t *testing.T) {
	p := bedrockprofile.BundledProfile()
	t.Setenv(runtimeWorkerEnv, "")
	got := currentProfileProvenance()
	if got.ProfileID != p.ID || got.GameVersion != p.GameVersion || got.Protocol != p.Protocol || got.RuntimeID != "bundled" {
		t.Fatalf("bundled provenance: %+v", got)
	}
	t.Setenv(runtimeWorkerEnv, "1")
	t.Setenv(workerProfileEnv, p.ID)
	t.Setenv(workerIDEnv, "suite-fixture")
	revision := strings.Repeat("a", 40)
	t.Setenv(workerDecoderEnv, revision)
	got = currentProfileProvenance()
	if got.RuntimeID != "suite-fixture" || got.DecoderRevision != revision {
		t.Fatalf("installed provenance: %+v", got)
	}
	t.Setenv(workerProfileEnv, "unsupported")
	got = currentProfileProvenance()
	if got.RuntimeID != "" || got.DecoderRevision != "" || got.ProfileID != p.ID {
		t.Fatalf("mismatched worker provenance: %+v", got)
	}
	t.Setenv(workerProfileEnv, p.ID)
	t.Setenv(workerDecoderEnv, "unknown")
	if got := currentProfileProvenance(); got.DecoderRevision != "" {
		t.Fatalf("invalid decoder revision accepted: %+v", got)
	}
}

func TestRuntimeWorkerProcess(t *testing.T) {
	if os.Getenv(runtimeWorkerEnv) == "1" {
		_, _ = fmt.Fprint(os.Stdout, "worker output")
		os.Exit(17)
	}
}

func TestRunRuntimePreservesOutputAndExit(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runRuntime(binary, []string{"-test.run=^TestRuntimeWorkerProcess$"}, &stdout, &stderr); code != 17 {
		t.Fatalf("worker exit %d, stderr %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "worker output") {
		t.Fatalf("worker output %q", stdout.String())
	}
}
