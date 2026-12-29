package bedrockprofile

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
)

const ManifestSchema = "bedrock-engineering-suite.runtime-manifest.v1"

// Manifest is signed as exact JSON bytes by the runtime publisher. The
// signature is a base64-encoded Ed25519 signature in the adjacent .sig file.
type Manifest struct {
	Schema         string    `json:"schema"`
	SourceRevision string    `json:"source_revision"`
	Runtime        Runtime   `json:"runtime"`
	Profiles       []Profile `json:"profiles"`
}

// VerifyManifest verifies the publisher signature, all artifact digests and
// their Go build provenance. The caller supplies a separately trusted key.
func VerifyManifest(path string, key ed25519.PublicKey) (Manifest, error) {
	m, err := verifyManifestMetadata(path, key)
	if err != nil {
		return m, err
	}
	dir := filepath.Dir(path)
	for _, a := range m.Runtime.Artifacts {
		if err := verifyArtifact(filepath.Join(dir, a.File), a, m.SourceRevision); err != nil {
			return m, fmt.Errorf("verify artifact %q: %w", a.File, err)
		}
	}
	return m, nil
}

// verifyManifestMetadata authenticates the manifest without requiring artifacts
// for other platforms to be installed locally.
func verifyManifestMetadata(path string, key ed25519.PublicKey) (Manifest, error) {
	var m Manifest
	_, name := filepath.Split(path)
	data, err := readSmallFile(path, 1<<20)
	if err != nil {
		return m, err
	}
	sigText, err := readSmallFile(path+".sig", 256)
	if err != nil {
		return m, err
	}
	return parseManifest(data, sigText, name, key)
}

func parseManifest(data, sigText []byte, name string, key ed25519.PublicKey) (Manifest, error) {
	var m Manifest
	if len(key) != ed25519.PublicKeySize {
		return m, fmt.Errorf("invalid publisher public key")
	}
	if !safeFileName(name) || !safeFileName(name+".sig") {
		return m, fmt.Errorf("invalid manifest file name")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigText)))
	if err != nil || !ed25519.Verify(key, data, sig) {
		return m, fmt.Errorf("invalid runtime manifest signature")
	}
	if err := checkJSONKeys(json.NewDecoder(bytes.NewReader(data)), 0); err != nil {
		return m, fmt.Errorf("invalid runtime manifest JSON: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return m, fmt.Errorf("decode runtime manifest: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return m, fmt.Errorf("unexpected trailing runtime manifest data")
	}
	if m.Schema != ManifestSchema || !revisionPattern.MatchString(m.SourceRevision) {
		return m, fmt.Errorf("invalid runtime manifest schema or source revision")
	}
	if err := (Catalog{Schema: Schema, Profiles: m.Profiles, Runtimes: []Runtime{m.Runtime}}).Validate(); err != nil {
		return m, fmt.Errorf("invalid runtime manifest: %w", err)
	}
	for _, a := range m.Runtime.Artifacts {
		if a.ManifestFile != name || a.SignatureFile != name+".sig" {
			return m, fmt.Errorf("artifact %q references a different manifest", a.File)
		}
	}
	return m, nil
}

// The standard JSON decoder accepts duplicate object keys, including keys
// that differ only by case when decoding into a struct.
func checkJSONKeys(d *json.Decoder, depth int) error {
	if depth > 32 {
		return fmt.Errorf("JSON nesting exceeds limit")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		keys := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || keys[strings.ToLower(name)] {
				return fmt.Errorf("invalid or duplicate object key %v", key)
			}
			keys[strings.ToLower(name)] = true
			if err := checkJSONKeys(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := checkJSONKeys(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
	_, err = d.Token()
	return err
}

func readSmallFile(path string, limit int64) ([]byte, error) {
	f, err := openRegularFile(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	return data, nil
}

func openRegularFile(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file: %s", path)
	}
	return os.Open(path)
}

func verifyArtifact(path string, a Artifact, revision string) error {
	f, err := openRegularFile(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, a.Size+1))
	if err != nil {
		return err
	}
	if n != a.Size || hex.EncodeToString(hash.Sum(nil)) != a.SHA256 {
		return fmt.Errorf("size or SHA-256 mismatch")
	}
	info, err := buildinfo.Read(f)
	if err != nil {
		return fmt.Errorf("read Go build information: %w", err)
	}
	return validateBuildInfo(info, a, revision)
}

func validateBuildInfo(info *debug.BuildInfo, a Artifact, revision string) error {
	const command = "github.com/NhanAZ/BedrockEngineeringSuite/cmd/bedrock-engineering-suite"
	if info.Path != command {
		return fmt.Errorf("unexpected Go command %q", info.Path)
	}
	settings := make(map[string]string, len(info.Settings))
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	if settings["GOOS"] != a.OS || settings["GOARCH"] != a.Arch {
		return fmt.Errorf("build platform does not match artifact")
	}
	if settings["vcs"] != "git" || settings["vcs.revision"] != revision || settings["vcs.modified"] != "false" {
		return fmt.Errorf("build must identify the clean Git revision %s", revision)
	}
	return nil
}

// GenerateCatalog verifies each manifest before producing a deterministic
// catalog. No artifact is executed and no network access is performed.
func GenerateCatalog(paths []string, key ed25519.PublicKey) (Catalog, error) {
	c := Catalog{Schema: Schema}
	for _, path := range paths {
		m, err := VerifyManifest(path, key)
		if err != nil {
			return Catalog{}, fmt.Errorf("verify %s: %w", path, err)
		}
		c.Runtimes = append(c.Runtimes, m.Runtime)
		c.Profiles = append(c.Profiles, m.Profiles...)
	}
	if err := c.Validate(); err != nil {
		return Catalog{}, err
	}
	sort.Slice(c.Runtimes, func(i, j int) bool { return c.Runtimes[i].ID < c.Runtimes[j].ID })
	sort.Slice(c.Profiles, func(i, j int) bool { return c.Profiles[i].ID < c.Profiles[j].ID })
	for i := range c.Runtimes {
		a := c.Runtimes[i].Artifacts
		sort.Slice(a, func(i, j int) bool { return a[i].OS+"/"+a[i].Arch < a[j].OS+"/"+a[j].Arch })
	}
	for i := range c.Profiles {
		sort.Strings(c.Profiles[i].Features)
	}
	return c, nil
}
