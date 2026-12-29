package v1

import (
	"os"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

// Set BES_SDK_INTEGRATION_BINARY to a freshly built suite executable.
func TestSuiteCaptureIntegration(t *testing.T) {
	executable := os.Getenv("BES_SDK_INTEGRATION_BINARY")
	if executable == "" {
		t.Skip("suite executable not provided")
	}
	root := t.TempDir()
	recorder, err := capture.New(root, capture.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recorder.Record(t.Context(), capture.Record{Event: capture.Event{Kind: "session.spawned"}}); err != nil {
		t.Fatal(err)
	}
	if err := recorder.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	client, err := New(executable)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := client.Verify(t.Context(), root)
	if err != nil || verified.CaptureID == "" || verified.Events == 0 || len(verified.Issues) != 0 {
		t.Fatalf("verify=%+v error=%v", verified, err)
	}
	analyzed, err := client.Analyze(t.Context(), root)
	if err != nil || analyzed.Schema != CaptureSchema || analyzed.CaptureID != verified.CaptureID || analyzed.ObservedEvents == 0 {
		t.Fatalf("analyze=%+v error=%v", analyzed, err)
	}
}
