package bedrockprofile

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/appdata"
)

// PublisherKeyHex is set by the release build when a publisher key is
// established. An unconfigured build can use its bundled profile only.
var PublisherKeyHex string

func PublisherKey() (ed25519.PublicKey, error) {
	key, err := hex.DecodeString(PublisherKeyHex)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("no valid runtime publisher key is configured")
	}
	return ed25519.PublicKey(key), nil
}

func RuntimeRoot() (string, error) {
	root, err := appdata.Path()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "runtimes"), nil
}

// InstalledCatalog reads and verifies installed manifests for this platform.
// A damaged installation is reported rather than silently skipped.
func InstalledCatalog(root string, key ed25519.PublicKey) (Catalog, map[string]string, error) {
	c := Catalog{Schema: Schema}
	paths := map[string]string{}
	if root == "" || len(key) != ed25519.PublicKeySize {
		return c, paths, fmt.Errorf("runtime root and publisher key are required")
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return c, paths, nil
	}
	if err != nil {
		return c, paths, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".stage-") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			return c, paths, err
		}
		var manifestPath string
		for _, file := range files {
			if strings.HasSuffix(file.Name(), ".sig") {
				if manifestPath != "" {
					return c, paths, fmt.Errorf("multiple manifests in runtime %q", entry.Name())
				}
				manifestPath = filepath.Join(dir, strings.TrimSuffix(file.Name(), ".sig"))
			}
		}
		if manifestPath == "" {
			return c, paths, fmt.Errorf("missing manifest in runtime %q", entry.Name())
		}
		m, err := verifyManifestMetadata(manifestPath, key)
		if err != nil {
			return c, paths, fmt.Errorf("runtime %q: %w", entry.Name(), err)
		}
		if m.Runtime.ID != entry.Name() {
			return c, paths, fmt.Errorf("runtime directory %q does not match its manifest", entry.Name())
		}
		artifact, err := platformArtifact(m.Runtime)
		if err != nil {
			return c, paths, err
		}
		if err := verifyArtifact(filepath.Join(dir, artifact.File), artifact, m.SourceRevision); err != nil {
			return c, paths, fmt.Errorf("runtime %q: %w", entry.Name(), err)
		}
		paths[m.Runtime.ID] = manifestPath
		c.Runtimes = append(c.Runtimes, m.Runtime)
		c.Profiles = append(c.Profiles, m.Profiles...)
	}
	if len(c.Runtimes) != 0 {
		if err := c.Validate(); err != nil {
			return c, paths, err
		}
	}
	return c, paths, nil
}

func ResolveFromRoot(root, selection string, key ed25519.PublicKey) (Resolved, error) {
	c, paths, err := InstalledCatalog(root, key)
	if err != nil {
		return Resolved{}, err
	}
	if len(c.Profiles) == 0 {
		return Resolved{}, fmt.Errorf("%w: %q", ErrUnsupportedVersion, selection)
	}
	return ResolveInstalled(c, selection, paths, key)
}
