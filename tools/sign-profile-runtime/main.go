// Command sign-profile-runtime signs a clean, stamped suite runtime for local
// publication by an explicitly supplied publisher key.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"debug/buildinfo"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
)

func main() {
	binary := flag.String("binary", "", "suite executable")
	version := flag.String("version", "", "exact game version")
	protocol := flag.Int("protocol", 0, "network protocol")
	decoder := flag.String("decoder", "", "pinned decoder revision")
	source := flag.String("source", "", "clean suite source revision")
	key := flag.String("key", "", "publisher Ed25519 PKCS#8 PEM file")
	flag.Parse()
	if flag.NArg() != 0 {
		fail(fmt.Errorf("unexpected arguments"))
	}
	if err := signRuntime(*binary, *version, *protocol, *decoder, *source, *key); err != nil {
		fail(err)
	}
}

func fail(err error) {
	_, _ = fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func signRuntime(binary, version string, protocol int, decoder, source, keyPath string) error {
	revision := regexp.MustCompile(`^[0-9a-f]{40}$`)
	if binary == "" || keyPath == "" || !revision.MatchString(source) || !revision.MatchString(decoder) {
		return fmt.Errorf("binary, publisher key and exact Git revisions are required")
	}
	decoders := map[string]string{
		"1.26.60": "b1ae00c268e1112b16c5f3b9478a7f34f050a93d",
		"1.26.61": "b1ae00c268e1112b16c5f3b9478a7f34f050a93d",
		"1.26.62": "919edf3437f1631fb010097da465478760928207",
		"1.26.66": "aebfc773f19cb8f5ec2053dd1768327b3a7b744f",
	}
	if protocol != 2225 || decoders[version] != decoder {
		return fmt.Errorf("unsupported profile or decoder revision")
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		return fmt.Errorf("read build identity: %w", err)
	}
	if info.Path != "github.com/NhanAZ/BedrockEngineeringSuite/cmd/bedrock-engineering-suite" {
		return fmt.Errorf("unexpected Go command %q", info.Path)
	}
	settings := buildSettings(info)
	if settings["vcs"] != "git" || settings["vcs.revision"] != source || settings["vcs.modified"] != "false" {
		return fmt.Errorf("binary must identify clean source revision %s", source)
	}
	file, err := os.Open(binary)
	if err != nil {
		return err
	}
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	rawKey, err := os.ReadFile(keyPath)
	if err != nil {
		return err
	}
	block, rest := pem.Decode(rawKey)
	if block == nil || block.Type != "PRIVATE KEY" || len(rest) != 0 {
		return fmt.Errorf("expected one PKCS#8 private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("parse publisher key: %w", err)
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return fmt.Errorf("publisher key must be Ed25519")
	}
	id := fmt.Sprintf("suite-%d-%s-%s", protocol, version, source[:12])
	manifest := bedrockprofile.Manifest{
		Schema: bedrockprofile.ManifestSchema, SourceRevision: source,
		Runtime: bedrockprofile.Runtime{ID: id, Protocol: int32(protocol), DecoderRevision: decoder,
			Artifacts: []bedrockprofile.Artifact{{OS: settings["GOOS"], Arch: settings["GOARCH"],
				File: filepath.Base(binary), Size: size, SHA256: hex.EncodeToString(hash.Sum(nil)),
				ManifestFile: "runtime.json", SignatureFile: "runtime.json.sig"}}},
		Profiles: []bedrockprofile.Profile{{ID: "stable-" + version, GameVersion: version,
			Channel: bedrockprofile.Stable, Protocol: int32(protocol), RuntimeID: id,
			Features: []string{"capture", "golem-network", "mcp", "proxy"}, Support: bedrockprofile.Supported}},
	}
	if err := (bedrockprofile.Catalog{Schema: bedrockprofile.Schema, Profiles: manifest.Profiles,
		Runtimes: []bedrockprofile.Runtime{manifest.Runtime}}).Validate(); err != nil {
		return err
	}
	body, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	signature := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, body)))
	path := filepath.Join(filepath.Dir(binary), "runtime.json")
	if err := writeNew(path, body); err != nil {
		return err
	}
	if err := writeNew(path+".sig", signature); err != nil {
		return err
	}
	publicKey, ok := key.Public().(ed25519.PublicKey)
	if !ok {
		return fmt.Errorf("unexpected publisher public key type")
	}
	_, err = bedrockprofile.VerifyManifest(path, publicKey)
	return err
}

func buildSettings(info *debug.BuildInfo) map[string]string {
	settings := make(map[string]string, len(info.Settings))
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	return settings
}

func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}
