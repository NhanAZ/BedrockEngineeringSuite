package bds

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestManagerBuildSelectionAndOwnership(t *testing.T) {
	if runtime.GOARCH != "amd64" || runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("BDS process tests require Windows or Linux amd64")
	}
	root := t.TempDir()
	manager, err := NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close(context.Background()) })
	builds, err := manager.ListBuilds()
	if err != nil || len(builds) != 0 {
		t.Fatalf("empty builds: %v, %v", builds, err)
	}
	_, err = manager.Create(t.Context(), "../outside", "test")
	requireLifecycleCode(t, err, "unknown_build")
	if _, _, err := manager.LogTail("../outside", 20); err == nil {
		t.Fatal("accepted an instance path")
	}
	if err := manager.Stop(t.Context(), "external"); err == nil {
		t.Fatal("stopped an unowned process")
	} else {
		requireLifecycleCode(t, err, "not_owned")
	}
	exe := "bedrock_server"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	data := testArchive(t, archiveEntry{exe, "synthetic executable", 0o755},
		archiveEntry{"server.properties", "online-mode=true\n", 0o644})
	build := fixtureBuild(Platform(runtime.GOOS), Stable)
	build.ExpectedSize = int64(len(data))
	buildsRoot := filepath.Join(root, "builds")
	installed, err := install(t.Context(), buildsRoot, build, archiveClient(data, 200))
	if err != nil {
		t.Fatal(err)
	}
	builds, err = manager.ListBuilds()
	if err != nil || len(builds) != 1 || builds[0].ID != filepath.Base(installed.Directory) {
		t.Fatalf("builds: %v, %v", builds, err)
	}
	instance, err := manager.Create(t.Context(), builds[0].ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Create(t.Context(), builds[0].ID, "test"); err == nil {
		t.Fatal("overwrote an instance")
	}
	process, err := start(t.Context(), instance.Directory, 5*time.Second, time.Second, helperCommand(t, "ready"))
	if err != nil {
		t.Fatal(err)
	}
	manager.mu.Lock()
	manager.processes["test"] = process
	manager.mu.Unlock()
	instances, err := manager.ListInstances()
	if err != nil || len(instances) != 1 || instances[0].State != "running" {
		t.Fatalf("instances: %v, %v", instances, err)
	}
	requireLifecycleCode(t, manager.Start(t.Context(), "test"), "instance_locked")
	if err := manager.Stop(t.Context(), "test"); err != nil {
		t.Fatal(err)
	}
	tail, _, err := manager.LogTail("test", 100)
	if err != nil || !strings.Contains(string(tail), "stopped") {
		t.Fatalf("log: %q, %v", tail, err)
	}
	process, err = start(t.Context(), instance.Directory, 5*time.Second, time.Second, helperCommand(t, "ready"))
	if err != nil {
		t.Fatal(err)
	}
	manager.mu.Lock()
	manager.processes["test"] = process
	manager.mu.Unlock()
	if err := manager.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(instance.Directory, ".running.lock")); !os.IsNotExist(err) {
		t.Fatalf("process lock remains after close: %v", err)
	}
	requireLifecycleCode(t, manager.Start(t.Context(), "test"), "manager_closed")
}

func TestManagerRejectsRedirectedDirectories(t *testing.T) {
	root := t.TempDir()
	manager, err := NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "builds")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := manager.ListBuilds(); err == nil {
		t.Fatal("followed a symlinked builds directory")
	}
}
