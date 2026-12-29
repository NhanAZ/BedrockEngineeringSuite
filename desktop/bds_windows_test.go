package main

import (
	"path/filepath"
	"testing"
)

func TestDesktopBDSManagement(t *testing.T) {
	d := &Desktop{}
	root := t.TempDir()
	view, err := d.BDSOpen(root)
	if err != nil || len(view.Builds) != 0 || len(view.Instances) != 0 {
		t.Fatalf("open empty root: %+v, %v", view, err)
	}
	if _, err := d.BDSCreate("../outside", "test"); err == nil {
		t.Fatal("accepted an unknown build")
	}
	if _, err := d.BDSStart("../outside"); err == nil {
		t.Fatal("accepted an instance path")
	}
	if _, err := d.BDSReadLog("../outside"); err == nil {
		t.Fatal("accepted a log path")
	}
	if _, err := d.BDSOpen(filepath.Join(root, "missing")); err == nil {
		t.Fatal("accepted a missing root")
	}
	if _, err := d.BDSList(); err != nil {
		t.Fatalf("failed open replaced the current root: %v", err)
	}
	if _, err := d.BDSOpen(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := d.closeBDS(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.BDSOpen(root); err == nil {
		t.Fatal("reopened manager during shutdown")
	}
}
