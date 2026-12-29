package bedrockprofile

import (
	"errors"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func TestResolveBundledExactOnly(t *testing.T) {
	p := BundledProfile()
	if p.GameVersion != protocol.CurrentVersion || p.Protocol != protocol.CurrentProtocol {
		t.Fatal("bundled profile does not match compiled protocol")
	}
	for _, selection := range []string{"", p.ID, p.GameVersion} {
		got, ok := ResolveBundled(selection)
		if !ok || got.ID != p.ID {
			t.Fatalf("selection %q did not resolve", selection)
		}
	}
	for _, selection := range []string{"2259", "1.26.70", " " + p.GameVersion, "unknown"} {
		if _, ok := ResolveBundled(selection); ok {
			t.Fatalf("unexpected fallback for %q", selection)
		}
	}
}

func TestResolveInstalledRejectsUnsupportedSelections(t *testing.T) {
	c := validCatalog()
	c.Profiles[1].Support = Archived
	for _, selection := range []string{"", "2259", "missing", c.Profiles[1].ID, c.Profiles[0].ID} {
		if _, err := ResolveInstalled(c, selection, nil, nil); !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("selection %q: expected unsupported version, got %v", selection, err)
		}
	}
	c.Profiles[1].GameVersion = c.Profiles[0].GameVersion
	c.Profiles[1].Channel = Preview
	c.Profiles[1].ID = "preview-" + c.Profiles[1].GameVersion
	if _, err := ResolveInstalled(c, c.Profiles[0].GameVersion, nil, nil); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("ambiguous version: %v", err)
	}
}
