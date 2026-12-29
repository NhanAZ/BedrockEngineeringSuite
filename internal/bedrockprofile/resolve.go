package bedrockprofile

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// ErrUnsupportedVersion indicates that a selection cannot be used locally.
var ErrUnsupportedVersion = errors.New("unsupported Bedrock version")

// BundledProfile returns the exact version compiled into this suite binary.
func BundledProfile() Profile {
	return Profile{
		ID: "stable-" + protocol.CurrentVersion, GameVersion: protocol.CurrentVersion,
		Channel: Stable, Protocol: protocol.CurrentProtocol, RuntimeID: "bundled",
		Features: []string{"capture", "golem-network", "mcp", "proxy"}, Support: Supported,
	}
}

// ResolveBundled accepts the default, exact game version or profile ID.
// It never substitutes the bundled profile for another selection.
func ResolveBundled(selection string) (Profile, bool) {
	p := BundledProfile()
	if selection == "" || selection == p.ID || selection == p.GameVersion {
		return p, true
	}
	return Profile{}, false
}

// Resolved identifies the exact verified installed executable to launch.
type Resolved struct {
	Profile    Profile
	Runtime    Runtime
	Artifact   Artifact
	Executable string
}

// ResolveInstalled selects an exact profile and verifies the installed
// manifest and executable for the current platform. installed maps runtime
// IDs to manifest paths. No network activity or fallback is performed.
func ResolveInstalled(c Catalog, selection string, installed map[string]string, key ed25519.PublicKey) (Resolved, error) {
	var result Resolved
	selected, err := selectProfile(c, selection)
	if err != nil {
		return result, err
	}
	var target Runtime
	for _, r := range c.Runtimes {
		if r.ID == selected.RuntimeID {
			target = r
			break
		}
	}
	artifact, err := platformArtifact(target)
	if err != nil {
		return result, err
	}
	path, ok := installed[target.ID]
	if !ok || path == "" {
		return result, fmt.Errorf("%w: runtime %q is not installed", ErrUnsupportedVersion, target.ID)
	}
	m, err := verifyManifestMetadata(path, key)
	if err != nil {
		return result, fmt.Errorf("verify installed runtime %q: %w", target.ID, err)
	}
	if !sameRuntime(target, m.Runtime) || !containsProfile(m.Profiles, selected) {
		return result, fmt.Errorf("installed runtime %q does not match the catalog", target.ID)
	}
	executable := filepath.Join(filepath.Dir(path), artifact.File)
	if err := verifyArtifact(executable, artifact, m.SourceRevision); err != nil {
		return result, fmt.Errorf("verify installed runtime %q: %w", target.ID, err)
	}
	return Resolved{Profile: selected, Runtime: target, Artifact: artifact, Executable: executable}, nil
}

func selectProfile(c Catalog, selection string) (Profile, error) {
	if err := c.Validate(); err != nil {
		return Profile{}, fmt.Errorf("invalid profile catalog: %w", err)
	}
	var selected *Profile
	for i := range c.Profiles {
		p := &c.Profiles[i]
		if selection != "" && (selection == p.ID || selection == p.GameVersion) {
			if selected != nil {
				return Profile{}, fmt.Errorf("%w: ambiguous selection %q; use a profile ID", ErrUnsupportedVersion, selection)
			}
			selected = p
		}
	}
	if selected == nil || selected.Support == Archived {
		return Profile{}, fmt.Errorf("%w: %q", ErrUnsupportedVersion, selection)
	}
	return *selected, nil
}

func platformArtifact(target Runtime) (Artifact, error) {
	for _, a := range target.Artifacts {
		if a.OS == runtime.GOOS && a.Arch == runtime.GOARCH {
			return a, nil
		}
	}
	return Artifact{}, fmt.Errorf("%w: runtime %q has no build for %s/%s", ErrUnsupportedVersion, target.ID, runtime.GOOS, runtime.GOARCH)
}

func sameRuntime(a, b Runtime) bool {
	if a.ID != b.ID || a.Protocol != b.Protocol || a.DecoderRevision != b.DecoderRevision || len(a.Artifacts) != len(b.Artifacts) {
		return false
	}
	for _, artifact := range a.Artifacts {
		if !slices.Contains(b.Artifacts, artifact) {
			return false
		}
	}
	return true
}

func containsProfile(profiles []Profile, selected Profile) bool {
	for _, p := range profiles {
		if p.ID != selected.ID || p.GameVersion != selected.GameVersion || p.Channel != selected.Channel ||
			p.Protocol != selected.Protocol || p.RuntimeID != selected.RuntimeID || p.Support != selected.Support {
			continue
		}
		a, b := slices.Clone(p.Features), slices.Clone(selected.Features)
		slices.Sort(a)
		slices.Sort(b)
		return slices.Equal(a, b)
	}
	return false
}
