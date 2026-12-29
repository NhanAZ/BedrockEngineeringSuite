package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func TestDesktopFileWorkflows(t *testing.T) {
	dir := os.Getenv("BDP_DESKTOP_BIN")
	if dir == "" {
		t.Skip("run the platform desktop build script to test the packaged CLI")
	}
	d := Desktop{dir: dir}
	root := t.TempDir()
	input, session := filepath.Join(root, "source file.jsonl"), filepath.Join(root, "imported capture")
	sample := `{"proxypass":1,"start":"2026-01-02T00:00:00Z"}
{"direction":"client_bound","time":"2026-01-02T00:00:01Z","id":9,"name":"Example","bytes":"CQ==" }`
	if err := os.WriteFile(input, []byte(sample), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(q Request) Status {
		t.Helper()
		if err := d.Start(q); err != nil {
			t.Fatal(err)
		}
		s := waitDesktopTask(t, &d, func(s Status) bool { return !s.Running })
		if s.Failure != "" || s.Exit != 0 {
			t.Fatal(q.Command, s.Failure, s.Log)
		}
		return s
	}
	if s := run(Request{Command: "import", Args: []string{"proxypass", input, session}}); s.Path != session {
		t.Fatal("wrong import destination")
	}
	if err := d.OpenCapture(session, false); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	d.api(w, httptest.NewRequestWithContext(t.Context(), "GET", "/api/events", nil))
	if w.Code != 200 || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("capture events unavailable: %d", w.Code)
	}
	d.CloseCapture()
	raw := filepath.Join(root, "original.bin")
	run(Request{Command: "inspect", Args: []string{"--format=raw", "--sequence=1", session}, Output: raw})
	if b, err := os.ReadFile(raw); err != nil || string(b) != sample {
		t.Fatal("raw export lost source bytes", err)
	}
	if !json.Valid([]byte(run(Request{Command: "analyze", Args: []string{session}}).Log)) {
		t.Fatal("invalid analysis")
	}
	if run(Request{Command: "explain", Args: []string{session}}).Log == "" {
		t.Fatal("missing explanation")
	}
	out := filepath.Join(root, "session.bdpcap")
	run(Request{Command: "export", Args: []string{session, out}})
	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.File) < 3 || r.Comment != capture.SchemaVersion {
		t.Fatal("archive entries or schema missing")
	}
	manifest, err := r.Open("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	archived, err := io.ReadAll(manifest)
	_ = manifest.Close()
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(session, "manifest.json"))
	if err != nil || !bytes.Equal(archived, original) {
		t.Fatal("exported manifest differs from capture", err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}
