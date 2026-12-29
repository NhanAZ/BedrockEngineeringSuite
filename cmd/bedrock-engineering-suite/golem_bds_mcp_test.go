package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bds"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBDSMCPManagement(t *testing.T) {
	if runtime.GOARCH != "amd64" || runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("BDS instances require Windows or Linux amd64")
	}
	root := t.TempDir()
	buildID := "1.26.71.1-stable-" + runtime.GOOS
	buildDir := filepath.Join(root, "builds", buildID)
	if err := os.MkdirAll(buildDir, 0o700); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	executable := "bedrock_server"
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	for name, body := range map[string]string{executable: "synthetic", "server.properties": "online-mode=true\n"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archive.Bytes())
	receipt := bds.Receipt{
		Schema: "bedrock-engineering-suite.bds-installation.v1", SHA256: hex.EncodeToString(digest[:]),
		Build: bds.Build{
			Version: "1.26.71.1", Channel: bds.Stable, Platform: bds.Platform(runtime.GOOS),
			DownloadURL:  "https://www.minecraft.net/bedrockdedicatedserver/bin-" + map[string]string{"windows": "win", "linux": "linux"}[runtime.GOOS] + "/bedrock-server-1.26.71.1.zip",
			Source:       bds.Source{Kind: "official_links", URL: "https://net-secondary.web.minecraft-services.net/api/v1.0/download/links", Revision: strings.Repeat("a", 64)},
			ExpectedSize: int64(archive.Len()),
		},
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string][]byte{"receipt.json": data, "archive.zip": archive.Bytes()} {
		if err := os.WriteFile(filepath.Join(buildDir, name), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session := startMCPTest(t, "--bds-root", root)
	contract := callTool(t, session, "agent_contract", nil, false)
	if !strings.Contains(contract, bdsContract) || !strings.Contains(contract, `"mode":"bds"`) {
		t.Fatalf("contract: %s", contract)
	}
	if result := callTool(t, session, "bds_list_builds", nil, false); !strings.Contains(result, buildID) {
		t.Fatalf("build list: %s", result)
	}
	if result := callTool(t, session, "bds_create_instance", map[string]any{"build_id": buildID, "name": "test"}, false); !strings.Contains(result, `"name":"test"`) {
		t.Fatalf("create: %s", result)
	}
	if result := callTool(t, session, "bds_list_instances", nil, false); !strings.Contains(result, `"state":"stopped"`) {
		t.Fatalf("instances: %s", result)
	}
	for _, tool := range []string{"bds_start_instance", "bds_stop_instance", "bds_log_tail"} {
		callTool(t, session, tool, map[string]any{"name": "../outside"}, true)
	}
	callTool(t, session, "bds_log_tail", map[string]any{"name": "test", "max_bytes": 65537}, true)
	callTool(t, session, "bds_create_instance", map[string]any{"build_id": "../outside", "name": "other"}, true)
}

func TestBDSMCPModeValidation(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"--bds-root", root, "--server", "localhost:1"},
		{"--bds-root", root, "--data", root},
		{"--bds-root", root, "--auth", "none"},
		{"--bds-root", root, "--timeout", "0s"},
		{"--bds-root", ""},
	} {
		if code := run(append([]string{"golem", "mcp"}, args...), io.Discard, io.Discard); code != 2 {
			t.Fatalf("%v: expected usage error, got %d", args, code)
		}
	}
}

// The opt-in test exercises the same MCP tools with an official local server.
func TestBDSMCPOfficial(t *testing.T) {
	if os.Getenv("BES_BDS_MCP_TEST") != "1" {
		t.Skip("set BES_BDS_MCP_TEST=1 and BES_BDS_TEST_CATALOG for the official BDS MCP test")
	}
	path := os.Getenv("BES_BDS_TEST_CATALOG")
	if path == "" {
		t.Fatal("BES_BDS_TEST_CATALOG is required")
	}
	// #nosec G703 -- The operator explicitly selects the local catalog.
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := bds.ReadCatalog(file)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("read catalog: %v, %v", err, closeErr)
	}
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	installed, err := bds.Install(ctx, filepath.Join(root, "builds"), catalog.Builds[0])
	if err != nil {
		t.Fatal(err)
	}
	session := startMCPTest(t, "--bds-root", root, "--timeout", "90s")
	call := func(name string, args map[string]any) string {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError || result.StructuredContent == nil {
			t.Fatalf("%s: %+v, %v", name, result, err)
		}
		data, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	buildID := filepath.Base(installed.Directory)
	call("bds_create_instance", map[string]any{"build_id": buildID, "name": "mcp"})
	call("bds_start_instance", map[string]any{"name": "mcp"})
	if result := call("bds_log_tail", map[string]any{"name": "mcp", "max_bytes": 8192}); !strings.Contains(result, "Server started.") {
		t.Fatal("BDS readiness missing from log tail")
	}
	call("bds_stop_instance", map[string]any{"name": "mcp"})
	t.Logf("BDS %s %s created, started, inspected and stopped through MCP", installed.Receipt.Build.Version, installed.Receipt.Build.Platform)
}
