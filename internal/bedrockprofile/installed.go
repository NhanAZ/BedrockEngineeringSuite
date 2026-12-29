package bedrockprofile

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"path/filepath"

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
	records, err := ListRuntimes(root, key)
	if err != nil {
		return Catalog{}, nil, err
	}
	state, err := readRuntimeState(root)
	if err != nil {
		return Catalog{}, nil, err
	}
	return catalogForState(records, state)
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
