package agentexamples

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func TestExamplesAgainstSyntheticCapture(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	suite := filepath.Join(t.TempDir(), "suite.exe")
	// #nosec G204 G702 -- Build the repository's fixed command into the test directory.
	build := exec.CommandContext(ctx, "go", "build", "-o", suite, "./cmd/bedrock-engineering-suite")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, output)
	}
	dir := t.TempDir()
	recorder, err := capture.New(dir, capture.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recorder.Record(ctx, capture.Record{Event: capture.Event{Kind: "packet.decoded", Packet: &capture.PacketInfo{ID: 1, Name: "Fixture"}}}); err != nil {
		t.Fatal(err)
	}
	if err := recorder.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cli", "mcp", "sdk"} {
		t.Run(name, func(t *testing.T) {
			var cmd *exec.Cmd
			if name == "cli" {
				pwsh, err := exec.LookPath("pwsh")
				if err != nil {
					t.Skip("PowerShell 7 is required for the CLI example")
				}
				// #nosec G204 G702 -- Run the checked-in example with test-owned paths.
				cmd = exec.CommandContext(ctx, pwsh, "-NoProfile", "-NonInteractive", "-File",
					filepath.Join(root, "examples", "agent", "cli.ps1"), "-Suite", suite, "-Capture", dir)
			} else {
				// #nosec G204 G702 -- Run one of the fixed repository examples.
				cmd = exec.CommandContext(ctx, "go", "run", "./examples/agent/"+name, suite, dir)
			}
			cmd.Dir = root
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("example: %v", err)
			}
			var result struct {
				CaptureID string `json:"capture_id"`
			}
			if err := json.Unmarshal(output, &result); err != nil || result.CaptureID == "" {
				t.Fatalf("invalid example result %s: %v", output, err)
			}
		})
	}
}
