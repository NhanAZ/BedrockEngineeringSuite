package bedrockprofile

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGenerateCatalogFromVerifiedBuild(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	root := t.TempDir()
	repo := filepath.Join(root, "source")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		// #nosec G703 -- All paths are constructed within this test's temporary directory.
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(repo, "go.mod"), []byte("module github.com/NhanAZ/BedrockEngineeringSuite\n\ngo 1.26.0\n"))
	write(filepath.Join(repo, "cmd", "bedrock-engineering-suite", "main.go"), []byte("package main\nfunc main() {}\n"))
	run := func(name string, args ...string) string {
		t.Helper()
		// #nosec G204 -- The test invokes only the fixed git and go commands below.
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GOWORK=off", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", name, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("git", "init", "-q")
	run("git", "-c", "core.autocrlf=false", "add", ".")
	run("git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-q", "--no-gpg-sign", "-m", "fixture")
	revision := run("git", "rev-parse", "HEAD")
	binary := filepath.Join(root, "suite.exe")
	run("go", "build", "-buildvcs=true", "-o", binary, "./cmd/bedrock-engineering-suite")
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{
		Schema: ManifestSchema, SourceRevision: revision,
		Runtime: Runtime{ID: "suite-2259", Protocol: 2259, DecoderRevision: revision,
			Artifacts: []Artifact{{OS: runtime.GOOS, Arch: runtime.GOARCH, File: "suite.exe",
				Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:]),
				ManifestFile: "runtime.json", SignatureFile: "runtime.json.sig"}}},
		Profiles: validCatalog().Profiles,
	}
	path := filepath.Join(root, "runtime.json")
	sign := func(m Manifest) {
		t.Helper()
		body, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		write(path, body)
		write(path+".sig", []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, body))))
	}
	sign(m)
	c, err := GenerateCatalog([]string{path}, pub)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Profiles) != 2 || len(c.Runtimes) != 1 {
		t.Fatalf("unexpected catalog: %+v", c)
	}
	// A second platform is intentionally unavailable on the server.
	m.Runtime.Artifacts = append(m.Runtime.Artifacts, Artifact{
		OS: "other", Arch: "other", File: "other.exe", Size: 1, SHA256: strings.Repeat("a", 64),
		ManifestFile: "runtime.json", SignatureFile: "runtime.json.sig",
	})
	sign(m)
	var downloads atomic.Int32
	files := http.FileServer(http.Dir(root))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/suite.exe" {
			downloads.Add(1)
		}
		if r.URL.Path == "/redirect.json" {
			http.Redirect(w, r, "http://example.invalid/runtime.json", http.StatusFound)
			return
		}
		files.ServeHTTP(w, r)
	}))
	defer server.Close()
	installRoot := filepath.Join(root, "installed")
	for range 2 {
		got, err := Install(ctx, installRoot, server.URL+"/runtime.json", m.Profiles[0].ID, pub, server.Client())
		if err != nil || got.Profile.ID != m.Profiles[0].ID {
			t.Fatalf("install: %+v, %v", got, err)
		}
	}
	if downloads.Load() != 1 {
		t.Fatalf("expected one selected artifact download, got %d", downloads.Load())
	}
	installedCatalog, paths, err := InstalledCatalog(installRoot, pub)
	if err != nil || len(installedCatalog.Profiles) != 2 || len(paths) != 1 {
		t.Fatalf("installed catalog: %+v, %v, %v", installedCatalog, paths, err)
	}
	if got, err := ResolveFromRoot(installRoot, m.Profiles[0].ID, pub); err != nil || got.Runtime.ID != m.Runtime.ID {
		t.Fatalf("resolve installed root: %+v, %v", got, err)
	}
	if remote, err := InspectRemote(ctx, server.URL+"/runtime.json", pub, server.Client()); err != nil || remote.Runtime.ID != m.Runtime.ID {
		t.Fatalf("inspect signed manifest: %+v, %v", remote, err)
	}
	if downloads.Load() != 1 {
		t.Fatal("manifest inspection downloaded a binary")
	}
	installedBinary := filepath.Join(installRoot, m.Runtime.ID, m.Runtime.Artifacts[0].File)
	write(installedBinary, []byte("modified installation"))
	if _, err := Install(ctx, installRoot, server.URL+"/runtime.json", m.Profiles[0].ID, pub, server.Client()); err == nil {
		t.Fatal("existing modified installation was overwritten")
	}
	write(installedBinary, data)
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := Install(cancelled, installRoot, server.URL+"/runtime.json", m.Profiles[0].ID, pub, server.Client()); err == nil {
		t.Fatal("cancelled installation accepted")
	}
	if _, err := Install(ctx, installRoot, server.URL+"/runtime.json", "unknown", pub, server.Client()); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("unknown selection: %v", err)
	}
	if _, err := Install(ctx, installRoot, "http://example.invalid/runtime.json", m.Profiles[0].ID, pub, server.Client()); err == nil {
		t.Fatal("insecure URL accepted")
	}
	if _, err := Install(ctx, installRoot, server.URL+"/redirect.json", m.Profiles[0].ID, pub, server.Client()); err == nil {
		t.Fatal("insecure redirect accepted")
	}
	write(binary, []byte("modified download"))
	failedRoot := filepath.Join(root, "failed")
	if _, err := Install(ctx, failedRoot, server.URL+"/runtime.json", m.Profiles[0].ID, pub, server.Client()); err == nil {
		t.Fatal("tampered download accepted")
	}
	entries, err := os.ReadDir(failedRoot)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed installation left files: %v, %v", entries, err)
	}
	write(binary, data)
	m.Runtime.Artifacts = m.Runtime.Artifacts[:1]
	sign(m)
	installed := map[string]string{m.Runtime.ID: path}
	for _, selection := range []string{c.Profiles[0].ID, c.Profiles[0].GameVersion, c.Profiles[1].ID} {
		resolved, err := ResolveInstalled(c, selection, installed, pub)
		if err != nil || resolved.Executable != binary || resolved.Runtime.ID != m.Runtime.ID {
			t.Fatalf("resolve %q: %+v, %v", selection, resolved, err)
		}
	}
	if _, err := ResolveInstalled(c, "missing", installed, pub); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("unknown profile: %v", err)
	}
	changed := c
	changed.Profiles = append([]Profile(nil), c.Profiles...)
	changed.Profiles[0].Support = Archived
	if _, err := ResolveInstalled(changed, changed.Profiles[0].ID, installed, pub); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("archived profile: %v", err)
	}
	changed.Profiles[0].Support = SecurityOnly
	if _, err := ResolveInstalled(changed, changed.Profiles[0].ID, installed, pub); err == nil {
		t.Fatal("catalog differing from signed profile accepted")
	}
	write(binary, []byte("modified executable"))
	if _, err := ResolveInstalled(c, c.Profiles[0].ID, installed, pub); err == nil {
		t.Fatal("modified installed executable accepted")
	}
	write(binary, data)
	if _, err := GenerateCatalog([]string{path, path}, pub); err == nil {
		t.Fatal("duplicate runtime accepted")
	}
	other, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyManifest(path, other); err == nil {
		t.Fatal("untrusted signature accepted")
	}
	m.SourceRevision = strings.Repeat("a", 40)
	sign(m)
	if _, err := VerifyManifest(path, pub); err == nil {
		t.Fatal("wrong source revision accepted")
	}
	m.SourceRevision = revision
	m.Runtime.Artifacts[0].Arch = "other"
	sign(m)
	if _, err := VerifyManifest(path, pub); err == nil {
		t.Fatal("wrong platform accepted")
	}
	m.Runtime.Artifacts[0].Arch = runtime.GOARCH
	m.Runtime.Artifacts[0].SHA256 = strings.Repeat("0", 64)
	sign(m)
	if _, err := VerifyManifest(path, pub); err == nil {
		t.Fatal("wrong digest accepted")
	}
	m.Runtime.Artifacts[0].SHA256 = hex.EncodeToString(digest[:])
	sign(m)
	write(path, []byte("tampered"))
	if _, err := VerifyManifest(path, pub); err == nil {
		t.Fatal("tampered manifest accepted")
	}
	duplicate := []byte(`{"schema":"first","Schema":"second"}`)
	write(path, duplicate)
	write(path+".sig", []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, duplicate))))
	if _, err := VerifyManifest(path, pub); err == nil {
		t.Fatal("duplicate manifest fields accepted")
	}
}
