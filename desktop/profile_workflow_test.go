package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
)

func TestDesktopInstalledProfileLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	root := t.TempDir()
	repo := filepath.Join(root, "source")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(repo, "go.mod"), []byte("module github.com/NhanAZ/BedrockEngineeringSuite\n\ngo 1.26.0\n"))
	write(filepath.Join(repo, "cmd", "bedrock-engineering-suite", "main.go"), []byte("package main\nfunc main() {}\n"))
	run := func(name string, args ...string) string {
		t.Helper()
		// #nosec G204 -- Fixed Go and Git commands build a private synthetic fixture.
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
	filename := "suite"
	if runtime.GOOS == "windows" {
		filename += ".exe"
	}
	binary := filepath.Join(root, filename)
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
	oldKey, oldClient := bedrockprofile.PublisherKeyHex, http.DefaultClient
	t.Cleanup(func() { bedrockprofile.PublisherKeyHex, http.DefaultClient = oldKey, oldClient })
	bedrockprofile.PublisherKeyHex = hex.EncodeToString(pub)
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, filepath.Join(root, "config"))
	}
	p := bedrockprofile.BundledProfile()
	p.ID, p.GameVersion, p.RuntimeID = "stable-1.26.72", "1.26.72", "suite-fixture"
	m := bedrockprofile.Manifest{
		Schema: bedrockprofile.ManifestSchema, SourceRevision: revision, Profiles: []bedrockprofile.Profile{p},
		Runtime: bedrockprofile.Runtime{ID: p.RuntimeID, Protocol: p.Protocol, DecoderRevision: revision,
			Artifacts: []bedrockprofile.Artifact{{OS: runtime.GOOS, Arch: runtime.GOARCH, File: filename,
				Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:]), ManifestFile: "runtime.json", SignatureFile: "runtime.json.sig"}}},
	}
	sign := func(manifest bedrockprofile.Manifest) {
		t.Helper()
		body, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(root, "runtime.json"), body)
		write(filepath.Join(root, "runtime.json.sig"), []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, body))))
	}
	sign(m)
	server := httptest.NewTLSServer(http.FileServer(http.Dir(root)))
	defer server.Close()
	http.DefaultClient = server.Client()
	address := server.URL + "/runtime.json"
	d := Desktop{}
	if list := d.BedrockProfiles(); !list.CanDownload || len(list.Profiles) != 1 || !list.Profiles[0].Bundled {
		t.Fatalf("initial profiles: %+v", list)
	}
	if _, err := d.InspectBedrockManifest(address); err != nil {
		t.Fatal(err)
	}
	if err := d.InstallBedrockProfile(address, p.ID); err != nil {
		t.Fatal(err)
	}
	next := m
	next.Runtime.ID = "suite-fixture-next"
	next.Profiles = append([]bedrockprofile.Profile(nil), m.Profiles...)
	next.Profiles[0].RuntimeID = next.Runtime.ID
	next.Runtime.Artifacts = append([]bedrockprofile.Artifact(nil), m.Runtime.Artifacts...)
	next.Runtime.Artifacts[0].SHA256 = strings.Repeat("0", 64)
	sign(next)
	if err := d.UpdateBedrockProfile(address, p.ID); err == nil {
		t.Fatal("accepted a corrupted download")
	}
	active := func(id string) {
		t.Helper()
		list := d.BedrockProfiles()
		for _, profile := range list.Profiles {
			if profile.ID == p.ID && profile.Installed && profile.RuntimeID == id {
				return
			}
		}
		t.Fatalf("active runtime %q missing: %+v", id, list)
	}
	active(m.Runtime.ID)
	next.Runtime.Artifacts[0].SHA256 = m.Runtime.Artifacts[0].SHA256
	sign(next)
	if err := d.UpdateBedrockProfile(address, p.ID); err != nil {
		t.Fatal(err)
	}
	active(next.Runtime.ID)
	if err := d.ActivateBedrockRuntime(p.ID, m.Runtime.ID); err != nil {
		t.Fatal(err)
	}
	active(m.Runtime.ID)
	if err := d.RollbackBedrockProfile(p.ID); err != nil {
		t.Fatal(err)
	}
	active(next.Runtime.ID)
	cmd, err := d.command(Request{Command: "golem network", BedrockVersion: p.ID})
	if err != nil || len(cmd.Args) < 4 || cmd.Args[1] != "--bedrock-version="+p.ID {
		t.Fatalf("profile pin: %v, %v", cmd, err)
	}
}
