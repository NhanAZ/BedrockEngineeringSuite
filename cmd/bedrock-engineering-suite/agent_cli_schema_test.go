package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/analysis"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capturearchive"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/captureimport"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/golem"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/golemnet"
	"github.com/google/jsonschema-go/jsonschema"
)

func TestDocumentedAgentCLISchemas(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "schemas", "agent-cli-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document jsonschema.Schema
	if err := json.Unmarshal(data, &document); err != nil || document.ID != "urn:bedrock-engineering-suite:agent-cli:1" {
		t.Fatalf("schema document: %v", err)
	}
	cases := []struct {
		definition string
		value      any
	}{
		{"captureEvent", capture.Event{Schema: capture.SchemaVersion}},
		{"inspectionSummary", inspectionRow{}},
		{"golemRequest", golem.Request{Op: "spawn", Args: map[string]any{"name": "Scout"}}},
		{"golemResponse", golem.Response{Schema: golem.AdapterSchema, Failure: &golem.Failure{Code: "invalid_argument", Message: "fixture"}}},
		{"networkRequest", networkScenarioRequest{Op: "report"}},
		{"networkResponse", networkScenarioResponse{Schema: golemnet.Schema, OK: true}},
		{"networkReport", golemnet.Report{Schema: golemnet.Schema}},
		{"analysisSummary", analysis.Summary{Schema: capture.SchemaVersion}},
		{"verifyResult", map[string]any{"capture_id": "fixture", "status": "closed", "events": 0, "blobs": 0, "issues": nil}},
		{"importResult", captureimport.Result{SHA: strings.Repeat("0", 64)}},
		{"exportResult", capturearchive.Result{SHA256: strings.Repeat("0", 64)}},
	}
	for _, tc := range cases {
		t.Run(tc.definition, func(t *testing.T) {
			schema := &jsonschema.Schema{Ref: "#/$defs/" + tc.definition, Defs: document.Defs}
			resolved, err := schema.Resolve(nil)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			var value any
			if err := json.Unmarshal(data, &value); err != nil {
				t.Fatal(err)
			}
			if err := resolved.Validate(value); err != nil {
				t.Fatalf("%s: %v", data, err)
			}
		})
	}
}
