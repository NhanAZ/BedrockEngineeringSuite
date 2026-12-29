package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run terminal entry points with a pipe for stdin, even when tests run in a terminal.
func TestAgentAuthPolicyProcess(t *testing.T) {
	if os.Getenv("BDP_TEST_AUTH_POLICY_PROCESS") == "1" {
		args := os.Args
		for i, arg := range args {
			if arg == "--" {
				os.Exit(run(args[i+1:], os.Stdout, os.Stderr))
			}
		}
		os.Exit(2)
	}
}

func TestAgentAuthenticationPolicyParity(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The empty experience selector fails locally before any token is requested.
	// No test can initiate a device login or contact a public service.
	for _, tc := range []struct {
		name, token, cli, mcp string
		configured, expired   bool
	}{
		{"unconfigured", "", "No authentication account is configured", "authentication is not ready", false, false},
		{"missing cache", "", "experience selector is empty", "authentication is not ready", true, false},
		{"expired cache", `{"refresh_token":"synthetic"}`, "local max-age", "authentication is not ready", true, true},
		{"malformed cache", "invalid synthetic cache", "decode authentication cache", "authentication is not ready", true, false},
		{"fresh cache", `{"refresh_token":"synthetic"}`, "experience selector is empty", "network Golem startup failed", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := isolatedAccounts(t)
			if tc.configured {
				if err := store.Upsert("Other", 0, true); err != nil {
					t.Fatal(err)
				}
				if err := store.Upsert("Selected", time.Hour, true); err != nil {
					t.Fatal(err)
				}
				if _, err := store.Use("Selected"); err != nil {
					t.Fatal(err)
				}
				account, err := store.Default()
				if err != nil || account.Name != "Selected" {
					t.Fatalf("selected account: %+v, %v", account, err)
				}
				if tc.token != "" {
					if err := os.MkdirAll(filepath.Dir(account.TokenPath), 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(account.TokenPath, []byte(tc.token), 0o600); err != nil {
						t.Fatal(err)
					}
					if tc.expired {
						old := time.Now().Add(-2 * time.Hour)
						if err := os.Chtimes(account.TokenPath, old, old); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			for _, args := range [][]string{{"run", "--upstream", "experience:"}, {"golem", "network", "--server", "experience:"}} {
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				// #nosec G204 -- Execute this test binary with fixed command arguments.
				cmd := exec.CommandContext(ctx, binary, append([]string{"-test.run=^TestAgentAuthPolicyProcess$", "--"}, args...)...)
				cmd.Env = append(os.Environ(), "BDP_TEST_AUTH_POLICY_PROCESS=1")
				cmd.Stdin = strings.NewReader("")
				var stdout, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				err := cmd.Run()
				cancel()
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(stderr.String(), tc.cli) {
					t.Errorf("%v exit=%v stderr=%s", args, err, &stderr)
				}
			}
			session := startMCPTest(t, "--server", "experience:", "--capture", filepath.Join(t.TempDir(), "capture"))
			result := callTool(t, session, "connect_server", nil, true)
			if !strings.Contains(result, tc.mcp) || strings.Contains(result, "synthetic") || strings.Contains(result, "Selected") {
				t.Errorf("MCP: %s", result)
			}
		})
	}
}
