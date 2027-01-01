package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/authcache"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bds"
	"golang.org/x/oauth2"
)

func TestManagedBDSTargetErrors(t *testing.T) {
	tokens := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "synthetic"})
	for _, selector := range []string{"bds:", "bds:" + filepath.Join(t.TempDir(), "missing")} {
		_, _, err := resolveNetworkTarget(t.Context(), selector, tokens)
		var failure *bds.LifecycleError
		if !errors.As(err, &failure) || failure.Code != "invalid_instance" {
			t.Fatalf("expected invalid_instance, got %v", err)
		}
		_, code, startupErr := startNetworkSession(t.Context(), networkOptions{server: selector}, tokens, "", io.Discard)
		if code == 0 || !errors.As(startupErr, &failure) || failure.Code != "invalid_instance" {
			t.Fatalf("expected typed startup failure, got %d, %v", code, startupErr)
		}
	}
	if _, _, err := resolveNetworkTarget(t.Context(), "bds:missing", nil); err == nil {
		t.Fatal("managed BDS accepted unauthenticated mode")
	}
	target, process, err := resolveNetworkTarget(t.Context(), "127.0.0.1:19132", nil)
	if err != nil || process != nil || target.Transport != "raknet" {
		t.Fatalf("literal target changed: %v, %v", target, err)
	}
}

func TestLocalNetherNetTarget(t *testing.T) {
	tokens := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "synthetic"})
	for _, selector := range []string{"nethernet-local:127.0.0.1:19142", "nethernet-local:[::1]:19132"} {
		target, process, err := resolveNetworkTarget(t.Context(), selector, tokens)
		if err != nil || process != nil || target.Transport != "nethernet" || target.Network == nil {
			t.Fatalf("local target %s: %v, %v", selector, target, err)
		}
	}
	for _, selector := range []string{"nethernet-local:example.com:19132", "nethernet-local:192.168.1.1:19132", "nethernet-local:127.0.0.1:0", "nethernet-local:127.0.0.1:65536"} {
		if _, _, err := resolveNetworkTarget(t.Context(), selector, tokens); err == nil {
			t.Fatalf("accepted %s", selector)
		}
	}
	if _, _, err := resolveNetworkTarget(t.Context(), "nethernet-local:127.0.0.1:19142", nil); err == nil {
		t.Fatal("accepted missing authentication")
	}
}

// This test owns the local instance and uses the same cached account as the CLI.
func TestManagedBDSNetworkSession(t *testing.T) {
	if os.Getenv("BES_BDS_NETWORK_TEST") != "1" {
		t.Skip("set BES_BDS_NETWORK_TEST=1 and BES_BDS_TEST_CATALOG for the official BDS CLI test")
	}
	path := os.Getenv("BES_BDS_TEST_CATALOG")
	if path == "" {
		t.Fatal("BES_BDS_TEST_CATALOG is required")
	}
	// #nosec G703 -- The operator explicitly selects the test catalog.
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := bds.ReadCatalog(file)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("read catalog: %v, %v", err, closeErr)
	}
	store, err := authcache.NewAccountStore()
	if err != nil {
		t.Fatal("locate cached account failed")
	}
	account, err := store.Default()
	if err != nil || !account.Cached || account.CacheExpired(time.Now()) {
		t.Fatal("a current authorized default account is required")
	}
	tokens, err := authcache.NewWithOptions(account.TokenPath, io.Discard, authcache.Options{CachedOnly: true})
	if err != nil {
		t.Fatal("configure cached authentication failed")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	installation, err := bds.Install(ctx, t.TempDir(), catalog.Builds[0])
	if err != nil {
		t.Fatal(err)
	}
	instance, err := bds.CreateInstance(ctx, t.TempDir(), "cli", installation.Directory)
	if err != nil {
		t.Fatal(err)
	}
	// This disposable test instance accepts the authorized test account.
	properties := filepath.Join(instance.Directory, "server", "server.properties")
	// #nosec G304 G703 -- Fixed file in the newly created test instance.
	data, err := os.ReadFile(properties)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "allow-list=true") {
		t.Fatal("expected the default BDS allow-list setting")
	}
	// #nosec G703 -- Fixed file in the newly created test instance.
	if err := os.WriteFile(properties, []byte(strings.Replace(string(data), "allow-list=true", "allow-list=false", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	captureDir := filepath.Join(t.TempDir(), "capture")
	session, code, err := startNetworkSession(ctx, networkOptions{
		server: "bds:" + instance.Directory, authMode: "device", maxHops: 1,
		connectTimeout: time.Minute, captureRoot: captureDir,
	}, tokens, "", &diagnostic)
	if code != 0 {
		if tail, _, logErr := bds.LogTail(instance.Directory, 16384); logErr == nil {
			for _, line := range strings.Split(string(tail), "\n") {
				if strings.Contains(line, " ERROR]") || strings.Contains(line, " WARN]") || strings.Contains(line, "Accepting clients") {
					t.Logf("local BDS diagnostic: %s", line)
				}
			}
		}
		t.Fatalf("managed session failed with code %d: %v, %s", code, err, diagnostic.String())
	}
	t.Cleanup(func() { _ = session.client.Close(); _ = session.closeTarget() })
	report := session.client.Snapshot()
	if !report.Spawned || !report.Authenticated || session.target.Transport != "nethernet" {
		t.Fatalf("unexpected session: spawned=%t authenticated=%t transport=%s", report.Spawned, report.Authenticated, session.target.Transport)
	}
	if err := session.client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCapture(nil, session.client.Snapshot()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(captureDir, "manifest.json")); err != nil {
		t.Fatalf("capture manifest missing after close: %v", err)
	}
	if err := session.closeTarget(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(instance.Directory, ".running.lock")); !os.IsNotExist(err) {
		t.Fatalf("BDS lock remains after shutdown: %v", err)
	}
	t.Logf("BDS %s %s, client %s, authenticated spawn and shutdown passed",
		instance.Build.Version, instance.Build.Platform, session.target.Transport)
}
