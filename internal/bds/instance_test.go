package bds

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func fixtureInstallation(t *testing.T, properties string) Installation {
	t.Helper()
	data := testArchive(t, archiveEntry{"bedrock_server", "synthetic executable", 0o755},
		archiveEntry{"server.properties", properties, 0o644})
	build := fixtureBuild(Linux, Stable)
	build.ExpectedSize = int64(len(data))
	installed, err := install(t.Context(), t.TempDir(), build, archiveClient(data, 200))
	if err != nil {
		t.Fatal(err)
	}
	return installed
}

func TestCreateInstanceIsolatesConfigurationAndPorts(t *testing.T) {
	installed := fixtureInstallation(t, "server-name=original\r\nlevel-name=original\r\nserver-port=19132\r\nserver-portv6=19133\r\nonline-mode=true\r\n")
	root := t.TempDir()
	first, err := CreateInstance(t.Context(), root, "first", installed.Directory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := CreateInstance(t.Context(), root, "second", installed.Directory)
	if err != nil {
		t.Fatal(err)
	}
	ports := map[int]bool{}
	for _, instance := range []Instance{first, second} {
		for _, port := range []int{instance.IPv4Port, instance.IPv6Port} {
			if port < 1 || port > 65535 || ports[port] {
				t.Fatalf("invalid or repeated port: %d", port)
			}
			ports[port] = true
		}
		config, err := os.ReadFile(filepath.Join(instance.Directory, "server", "server.properties"))
		if err != nil {
			t.Fatal(err)
		}
		for _, setting := range []string{"server-name=bes-" + instance.Name, "level-name=world",
			"server-port=" + strconv.Itoa(instance.IPv4Port), "server-portv6=" + strconv.Itoa(instance.IPv6Port), "online-mode=true"} {
			if !strings.Contains(string(config), setting+"\n") {
				t.Fatalf("missing %s in %s", setting, config)
			}
		}
		for _, dir := range []string{"server/worlds/world", "logs"} {
			if info, err := os.Stat(filepath.Join(instance.Directory, filepath.FromSlash(dir))); err != nil || !info.IsDir() {
				t.Fatalf("missing %s: %v", dir, err)
			}
		}
	}
	if _, err := CreateInstance(t.Context(), root, "FIRST", installed.Directory); err == nil {
		t.Fatal("existing instance overwritten")
	}
}

func TestCreateInstanceRejectsTamperingAndUnsafeNames(t *testing.T) {
	installed := fixtureInstallation(t, "server-name=original\n")
	root := t.TempDir()
	for _, name := range []string{"../world", "CON", "a/b", ""} {
		if _, err := CreateInstance(t.Context(), root, name, installed.Directory); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	if err := os.WriteFile(filepath.Join(installed.Directory, "archive.zip"), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateInstance(t.Context(), root, "test", installed.Directory); err == nil {
		t.Fatal("tampered installation accepted")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("failed creation left artifacts: %v, %v", entries, err)
	}
}

func TestCreateInstanceRejectsDuplicateSettingsAndCancellation(t *testing.T) {
	installed := fixtureInstallation(t, "server-port=19132\nserver-port=19133\n")
	root := t.TempDir()
	if _, err := CreateInstance(t.Context(), root, "test", installed.Directory); err == nil {
		t.Fatal("duplicate settings accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := CreateInstance(ctx, root, "cancelled", installed.Directory); err == nil {
		t.Fatal("cancelled creation succeeded")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("failed creation left artifacts: %v, %v", entries, err)
	}
}
