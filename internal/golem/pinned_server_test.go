package golem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestPinnedServerConformance runs only with explicitly supplied, locally built
// server and plugin PHARs. It creates and controls its own disposable world.
func TestPinnedServerConformance(t *testing.T) {
	target := os.Getenv("BDP_GOLEM_TEST_TARGET")
	if target == "" {
		t.Skip("set BDP_GOLEM_TEST_TARGET, BDP_GOLEM_TEST_SERVER and BDP_GOLEM_TEST_PLUGINS")
	}
	type identity struct{ revision, name, version string }
	identities := map[string]identity{
		"altay":   {"c175eb4672fd23a1fcf5aa54d78ec3529bb9960f", "Altay", "5.46.1+dev.9999"},
		"pmmp":    {"6a7cc02e9dff59b69241aa0bcffdb9903ce86beb", "PocketMine-MP", "5.44.4+dev.9999"},
		"axolotl": {"31a62bd1ae75f2a41dc98f2b18da5fe367bf4f21", "Axolotl-PM", "5.53.1+dev.9999"},
		"amber":   {"df98fda7fd3c0138897dbc5ecfa51bb99abc9bdb", "AmberPM", "1.8.0+dev.9999"},
	}
	want, ok := identities[target]
	if !ok {
		t.Fatalf("unknown server target %q", target)
	}
	server, plugins := os.Getenv("BDP_GOLEM_TEST_SERVER"), os.Getenv("BDP_GOLEM_TEST_PLUGINS")
	if server == "" || plugins == "" {
		t.Fatal("server PHAR and plugin directory are required")
	}
	php := os.Getenv("BDP_GOLEM_TEST_PHP")
	if php == "" {
		php = "php"
	}
	// #nosec G204 G702 -- The operator explicitly selects the local PHP executable and server PHAR for this opt-in test.
	meta, err := exec.CommandContext(t.Context(), php, "-r", "echo json_encode((new Phar($argv[1]))->getMetadata());", server).Output()
	if err != nil {
		t.Fatalf("read server PHAR metadata: %v", err)
	}
	var stamp struct {
		Git   string `json:"git"`
		Build int    `json:"build"`
	}
	if err := json.Unmarshal(meta, &stamp); err != nil || stamp.Git != want.revision || stamp.Build != 9999 {
		t.Fatalf("server PHAR stamp %s: %v", meta, err)
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	copyFile := func(src, dst string) {
		t.Helper()
		// #nosec G703 -- Source is an operator-selected local PHAR or a fixed plugin name.
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		// #nosec G703 -- Destination is a fixed name in the test's fresh temporary directory.
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	copyFile(server, filepath.Join(root, "PocketMine-MP.phar"))
	for _, name := range []string{"Golem.phar", "GolemAgent.phar"} {
		copyFile(filepath.Join(plugins, name), filepath.Join(root, "plugins", name))
	}
	socket, err := (&net.ListenConfig{}).ListenPacket(t.Context(), "udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address, ok := socket.LocalAddr().(*net.UDPAddr)
	if !ok {
		_ = socket.Close()
		t.Fatal("unexpected UDP address")
	}
	port := address.Port
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	settings := fmt.Sprintf("server-ip=127.0.0.1\nserver-port=%d\nenable-ipv6=off\nonline-mode=off\nenable-query=off\nlevel-name=conformance\n", port)
	for name, data := range map[string]string{
		"server.properties": settings,
		"pocketmine.yml":    "settings:\n  enable-dev-builds: true\nauto-updater:\n  enabled: false\nanonymous-statistics:\n  enabled: false\nnetwork:\n  nethernet:\n    enabled: false\n    builtin-signaling:\n      enabled: false\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var data string
	start := func() (Ready, func()) {
		t.Helper()
		log, err := os.CreateTemp(root, "server-*.log")
		if err != nil {
			t.Fatal(err)
		}
		// #nosec G204 G702 -- Opt-in test runs the operator-selected PHP with fixed arguments in its disposable directory.
		cmd := exec.CommandContext(t.Context(), php, "PocketMine-MP.phar", "--no-wizard", "--disable-ansi")
		cmd.Dir, cmd.Stdout, cmd.Stderr = root, log, log
		input, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		stopped := false
		stop := func() {
			if stopped {
				return
			}
			stopped = true
			_, _ = io.WriteString(input, "stop\n")
			_ = input.Close()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("server exit: %v (log %s)", err, log.Name())
				}
			case <-time.After(30 * time.Second):
				_ = cmd.Process.Kill()
				<-done
				t.Error("server did not stop within 30 seconds")
			}
			_ = log.Close()
		}
		t.Cleanup(stop)
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			for _, folder := range []string{"plugin_data", "plugins"} {
				candidate := filepath.Join(root, folder, "GolemAgent")
				if ready, err := ReadReady(candidate); err == nil && ready.Adapter != nil {
					if ready.Adapter.Server != (Server{Name: want.name, Version: want.version}) {
						t.Fatalf("unexpected server identity: %+v", ready.Adapter.Server)
					}
					data = candidate
					return ready, stop
				}
			}
			select {
			case err := <-done:
				stopped = true
				_ = log.Close()
				output, _ := os.ReadFile(log.Name())
				if len(output) > 8192 {
					output = output[len(output)-8192:]
				}
				t.Fatalf("server exited before readiness: %v; log tail:\n%s", err, output)
			case <-time.After(100 * time.Millisecond):
			}
		}
		output, _ := os.ReadFile(log.Name())
		if len(output) > 8192 {
			output = output[len(output)-8192:]
		}
		t.Fatalf("server readiness timed out; log tail:\n%s", output)
		return Ready{}, stop
	}
	first, stop := start()
	t.Logf("%s %s, revision %s", want.name, want.version, want.revision)
	for _, dir := range []string{"requests", "responses", "scripts"} {
		path := filepath.Join(data, dir)
		if runtime.GOOS == "windows" {
			// Windows modes do not describe the DACL. Check common broad
			// principals for write authority using the native ACL reader.
			check := exec.CommandContext(t.Context(), "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
$ErrorActionPreference = 'Stop'
$broad = @('S-1-1-0', 'S-1-5-11', 'S-1-5-32-545', 'S-1-5-32-546')
$write = [int]([System.Security.AccessControl.FileSystemRights]::Write -bor
  [System.Security.AccessControl.FileSystemRights]::Delete -bor
  [System.Security.AccessControl.FileSystemRights]::DeleteSubdirectoriesAndFiles -bor
  [System.Security.AccessControl.FileSystemRights]::ChangePermissions -bor
  [System.Security.AccessControl.FileSystemRights]::TakeOwnership)
 $acl = [System.IO.Directory]::GetAccessControl($env:BDP_TEST_MAILBOX)
foreach ($ace in $acl.GetAccessRules($true, $true, [System.Security.Principal.SecurityIdentifier])) {
  $sid = $ace.IdentityReference.Value
  if ($ace.AccessControlType -eq 'Allow' -and $sid -in $broad -and
      (([int]$ace.FileSystemRights -band $write) -ne 0)) { throw "Broad write access: $sid" }
}`)
			check.Env = append(os.Environ(), "BDP_TEST_MAILBOX="+path)
			if out, err := check.CombinedOutput(); err != nil {
				t.Fatalf("mailbox ACL %s: %s, %v", dir, out, err)
			}
		} else {
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm()&0o077 != 0 {
				t.Fatalf("mailbox %s must be private: %v", dir, err)
			}
		}
	}
	call := func(req Request) Response {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		r, err := Call(ctx, data, req)
		if err != nil {
			t.Fatalf("%s: %v", req.Op, err)
		}
		return r
	}
	if r := call(Request{Op: "capabilities"}); !r.OK {
		t.Fatalf("capabilities: %+v", r.Failure)
	}
	// An out-of-directory script must never execute.
	outside := filepath.Join(data, "outside.php")
	if err := os.WriteFile(outside, []byte("<?php throw new RuntimeException('outside executed');"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := call(Request{Op: "script", Args: map[string]any{"file": "../outside.php"}}); r.OK || r.Failure == nil || r.Failure.Code != "invalid_argument" {
		t.Fatalf("script boundary: %+v", r)
	}
	rootHandle, err := os.OpenRoot(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rootHandle.Close() }()
	const malformed = "00000000-0000-4000-8000-000000000001"
	if err := atomicWrite(rootHandle, filepath.Join("requests", malformed+".json"), []byte("{")); err != nil {
		t.Fatal(err)
	}
	if r := call(Request{Op: "list"}); !r.OK {
		t.Fatalf("mailbox failed after malformed input: %+v", r.Failure)
	}
	if got, err := os.ReadFile(filepath.Join(data, "requests", malformed+".json.claimed")); err != nil || !bytes.Equal(got, []byte("{")) {
		t.Fatalf("malformed evidence: %q, %v", got, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	_, err = Call(ctx, data, Request{Op: "wait", Args: map[string]any{"ticks": 100}})
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected interrupted request: %v", err)
	}
	if r := call(Request{Op: "list"}); !r.OK {
		t.Fatalf("mailbox failed after interruption: %+v", r.Failure)
	}
	fixture, err := filepath.Abs(filepath.Join("..", "..", "integrations", "golemagent"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BDP_GOLEM_TEST_DATA", data)
	t.Setenv("BDP_GOLEM_TEST_FIXTURES", fixture)
	t.Run("actions", TestDevelopmentServerIntegration)
	stop()
	second, stopAgain := start()
	if first.Boot == second.Boot {
		t.Fatal("restart reused the previous boot identity")
	}
	old := envelope{Schema: AdapterSchema, AdapterID: second.Adapter.ID, Boot: first.Boot,
		TransportID: "00000000-0000-4000-8000-000000000002", Deadline: time.Now().Add(15 * time.Second).UnixMilli(), Request: Request{ID: "old", Op: "reset"}}
	payload, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(rootHandle, filepath.Join("requests", old.TransportID+".json"), payload); err != nil {
		t.Fatal(err)
	}
	if r := call(Request{Op: "list"}); !r.OK {
		t.Fatalf("mailbox failed after restart: %+v", r.Failure)
	}
	response, err := os.ReadFile(filepath.Join(data, "responses", old.TransportID+".json"))
	var rejected Response
	if err != nil || json.Unmarshal(response, &rejected) != nil || rejected.OK || rejected.Failure == nil || rejected.Failure.Code != "identity_mismatch" {
		t.Fatalf("previous boot request was not rejected: %s, %v", response, err)
	}
	stopAgain()
	for i, boot := range []string{first.Boot, second.Boot} {
		verifyServerJournal(t, filepath.Join(data, "journal-"+boot+".jsonl"), boot, i == 0)
	}
}

func verifyServerJournal(t *testing.T, path, boot string, checkActions bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var elapsed uint64
	var sequence uint64
	var started bool
	var scripts int
	var malformed, interrupted bool
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var event AdapterEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		nanos, err := strconv.ParseUint(event.ElapsedNano, 10, 64)
		sequence++
		if err != nil || event.Boot != boot || event.Sequence != sequence || nanos < elapsed || event.AdapterSchema != AdapterSchema {
			t.Fatalf("invalid journal envelope at %d: %v", sequence, err)
		}
		elapsed = nanos
		if sequence == 1 {
			started = event.Kind == "runtime.start"
		}
		switch event.Kind {
		case "script.source":
			var source struct {
				SHA256 string `json:"sha256"`
				Base64 string `json:"source_base64"`
			}
			if err := json.Unmarshal(event.Data, &source); err != nil {
				t.Fatal(err)
			}
			raw, err := base64.StdEncoding.DecodeString(source.Base64)
			sum := sha256.Sum256(raw)
			if err != nil || fmt.Sprintf("%x", sum) != source.SHA256 {
				t.Fatal("journal script source hash mismatch")
			}
			scripts++
		case "request.rejected":
			var rejection struct {
				Reason string `json:"reason"`
			}
			if json.Unmarshal(event.Data, &rejection) == nil && rejection.Reason == "invalid_json" {
				malformed = true
			}
		case "response":
			var response Response
			if json.Unmarshal(event.Data, &response) == nil && response.Failure != nil &&
				(response.Failure.Code == "cancelled" || response.Failure.Code == "deadline_exceeded") {
				interrupted = true
			}
		}
	}
	if !started {
		t.Fatal("journal missing startup event")
	}
	if checkActions && (scripts < 2 || !malformed || !interrupted) {
		t.Fatalf("journal missing evidence: scripts=%d malformed=%t interrupted=%t", scripts, malformed, interrupted)
	}
}
