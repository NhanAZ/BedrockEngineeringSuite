package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/golem"
)

type cliMailboxRequest struct {
	Schema      string        `json:"schema"`
	Boot        string        `json:"boot"`
	AdapterID   string        `json:"adapter_id"`
	TransportID string        `json:"transport_id"`
	Request     golem.Request `json:"request"`
}

func cliTestMailbox(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"requests", "responses"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ready := golem.Ready{Schema: golem.Schema, Boot: "fixture-boot", Adapter: &golem.Adapter{
		Schema: golem.AdapterSchema, ID: "fixture", Version: "1",
		Server:       golem.Server{Name: "fixture", Version: "1"},
		Capabilities: golem.Capabilities{PlayerActions: []string{"state"}, SessionActions: []string{"list"}},
	}}
	data, err := json.Marshal(ready)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ready.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func cliNextRequest(t *testing.T, ctx context.Context, dir string, seen map[string]bool) cliMailboxRequest {
	t.Helper()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		files, err := filepath.Glob(filepath.Join(dir, "requests", "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if seen[file] {
				continue
			}
			data, err := os.ReadFile(file)
			if errors.Is(err, syscall.Errno(32)) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			var request cliMailboxRequest
			if err := json.Unmarshal(data, &request); err != nil {
				t.Fatal(err)
			}
			seen[file] = true
			return request
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}

func cliReply(t *testing.T, dir string, request cliMailboxRequest, failure *golem.Failure) {
	t.Helper()
	reply := golem.Response{Schema: request.Schema, Boot: request.Boot, AdapterID: request.AdapterID,
		TransportID: request.TransportID, ID: request.Request.ID, OK: failure == nil, Failure: failure}
	if failure == nil {
		reply.Result = json.RawMessage(`{"fixture":true}`)
	}
	data, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "responses", request.TransportID+".json")
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
}

func TestAgentCLIExitContracts(t *testing.T) {
	for _, mode := range []string{"success", "unsupported", "invalid-after-partial", "cancel-in-flight"} {
		t.Run(mode, func(t *testing.T) {
			dir := cliTestMailbox(t)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			input := "{\"id\":\"one\",\"op\":\"list\"}\n{\"id\":\"two\",\"op\":\"list\"}\n"
			if mode == "invalid-after-partial" {
				input = "{\"id\":\"one\",\"op\":\"list\"}\n{\"op\":\n"
			}
			var stdout, stderr bytes.Buffer
			done := make(chan int, 1)
			go func() { done <- runGolemInput(ctx, dir, strings.NewReader(input), &stdout, &stderr, 4*time.Second) }()
			seen := map[string]bool{}
			first := cliNextRequest(t, ctx, dir, seen)
			cliReply(t, dir, first, nil)
			if mode != "invalid-after-partial" {
				second := cliNextRequest(t, ctx, dir, seen)
				switch mode {
				case "success":
					cliReply(t, dir, second, nil)
				case "unsupported":
					cliReply(t, dir, second, &golem.Failure{Code: "unsupported_action", Message: "fixture"})
				case "cancel-in-flight":
					cancel()
				}
			}
			code := <-done
			wantCode := map[string]int{"success": 0, "unsupported": 1, "invalid-after-partial": 2, "cancel-in-flight": 1}[mode]
			if code != wantCode {
				t.Fatalf("exit=%d want=%d stderr=%s", code, wantCode, &stderr)
			}
			lines := bytes.Split(bytes.TrimSpace(stdout.Bytes()), []byte{'\n'})
			wantLines := 2
			if mode == "invalid-after-partial" || mode == "cancel-in-flight" {
				wantLines = 1
			}
			if len(lines) != wantLines {
				t.Fatalf("output=%s stderr=%s", &stdout, &stderr)
			}
			for i, line := range lines {
				var reply golem.Response
				if err := json.Unmarshal(line, &reply); err != nil {
					t.Fatal(err)
				}
				if i == 0 && (!reply.OK || reply.ID != "one") {
					t.Fatalf("first reply: %+v", reply)
				}
				if i == 1 && mode == "unsupported" && (reply.OK || reply.Failure == nil || reply.Failure.Code != "unsupported_action") {
					t.Fatalf("failure reply: %+v", reply)
				}
				if i == 1 && mode == "success" && (!reply.OK || reply.ID != "two") {
					t.Fatalf("second reply: %+v", reply)
				}
			}
			if mode == "cancel-in-flight" {
				files, err := filepath.Glob(filepath.Join(dir, "requests", "*.cancel"))
				if err != nil || len(files) != 1 {
					t.Fatalf("cancel markers=%v, %v", files, err)
				}
			}
			if mode != "success" && stderr.Len() == 0 && mode != "unsupported" {
				t.Fatal("missing diagnostic")
			}
		})
	}
}

func TestAgentCLINonInteractiveAuthRequired(t *testing.T) {
	const helper = "BDP_TEST_CLI_AUTH_HELPER"
	if os.Getenv(helper) == "1" {
		os.Exit(run([]string{"golem", "network", "--server", "127.0.0.1:19132"}, os.Stdout, os.Stderr))
	}
	_ = isolatedAccounts(t)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// #nosec G204 -- Execute this test binary with a fixed test selector.
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestAgentCLINonInteractiveAuthRequired$")
	cmd.Env = append(os.Environ(), helper+"=1")
	cmd.Stdin = strings.NewReader("")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || stdout.Len() != 0 ||
		!strings.Contains(stderr.String(), "No authentication account is configured") {
		t.Fatalf("exit=%v stdout=%s stderr=%s", err, &stdout, &stderr)
	}
}

func TestNetworkScenarioInputExitContracts(t *testing.T) {
	for _, input := range []string{`{}`, `{"op":"unknown"}`, `{"op":"report","extra":1}`, `{"op":"report"} {}`} {
		var stdout, stderr bytes.Buffer
		code := runNetworkScenario(t.Context(), nil, strings.NewReader(input), &stdout, &stderr, time.Second, nil)
		if code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Errorf("%s: exit=%d stdout=%s stderr=%s", input, code, &stdout, &stderr)
		}
	}
	var stdout, stderr bytes.Buffer
	code := runNetworkScenario(t.Context(), nil, strings.NewReader(
		"{\"id\":\"bad-wait\",\"op\":\"wait\",\"duration\":\"invalid\"}\n{\"op\":\"report\"}\n",
	), &stdout, &stderr, time.Second, nil)
	var response networkScenarioResponse
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &response); err != nil ||
		code != 1 || response.OK || response.ID != "bad-wait" || response.Error == "" {
		t.Fatalf("exit=%d response=%s error=%v", code, &stdout, err)
	}
}

type cliBrokenInput struct{}

func (cliBrokenInput) Read([]byte) (int, error) { return 0, errors.New("fixture input interrupted") }

func TestAgentCLIInterruptedInput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runGolemInput(t.Context(), t.TempDir(), cliBrokenInput{}, &stdout, &stderr, time.Second); code != 2 ||
		stdout.Len() != 0 || !strings.Contains(stderr.String(), "fixture input interrupted") {
		t.Fatalf("simulation exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runNetworkScenario(t.Context(), nil, cliBrokenInput{}, &stdout, &stderr, time.Second, nil); code != 1 ||
		stdout.Len() != 0 || !strings.Contains(stderr.String(), "fixture input interrupted") {
		t.Fatalf("network exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
	}
}
