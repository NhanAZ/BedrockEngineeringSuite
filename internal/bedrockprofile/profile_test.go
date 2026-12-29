package bedrockprofile

import (
	"encoding/json"
	"strings"
	"testing"
)

func validCatalog() Catalog {
	return Catalog{
		Schema: Schema,
		Profiles: []Profile{
			{ID: "stable-1.26.71", GameVersion: "1.26.71", Channel: Stable, Protocol: 2259,
				RuntimeID: "suite-2259", Features: []string{"capture", "proxy"}, Support: Supported},
			{ID: "stable-1.26.72", GameVersion: "1.26.72", Channel: Stable, Protocol: 2259,
				RuntimeID: "suite-2259", Features: []string{"capture"}, Support: SecurityOnly},
		},
		Runtimes: []Runtime{{
			ID: "suite-2259", Protocol: 2259, DecoderRevision: strings.Repeat("a", 40),
			Artifacts: []Artifact{{OS: "windows", Arch: "amd64", File: "suite.exe", Size: 123,
				SHA256: strings.Repeat("b", 64), ManifestFile: "suite.json", SignatureFile: "suite.json.sig"}},
		}},
	}
}

func TestCatalogRoundTripAndSharedRuntime(t *testing.T) {
	c := validCatalog()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Catalog
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatal(err)
	}
	if decoded.Profiles[0].RuntimeID != decoded.Profiles[1].RuntimeID {
		t.Fatal("compatible game versions must be able to share a runtime")
	}
}

func TestCatalogRejectsInvalidMetadata(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Catalog)
	}{
		{"schema", func(c *Catalog) { c.Schema = "unknown" }},
		{"empty", func(c *Catalog) { c.Profiles = nil }},
		{"version", func(c *Catalog) { c.Profiles[0].GameVersion = "2259" }},
		{"protocol as ID", func(c *Catalog) { c.Profiles[0].ID = "2259" }},
		{"channel", func(c *Catalog) { c.Profiles[0].Channel = "beta" }},
		{"support", func(c *Catalog) { c.Profiles[0].Support = "unknown" }},
		{"duplicate ID", func(c *Catalog) { c.Profiles[1].ID = c.Profiles[0].ID }},
		{"duplicate version", func(c *Catalog) { c.Profiles[1].GameVersion = c.Profiles[0].GameVersion }},
		{"missing runtime", func(c *Catalog) { c.Profiles[0].RuntimeID = "missing" }},
		{"protocol mismatch", func(c *Catalog) { c.Profiles[0].Protocol++ }},
		{"duplicate feature", func(c *Catalog) { c.Profiles[0].Features = []string{"capture", "capture"} }},
		{"duplicate runtime", func(c *Catalog) { c.Runtimes = append(c.Runtimes, c.Runtimes[0]) }},
		{"revision", func(c *Catalog) { c.Runtimes[0].DecoderRevision = "main" }},
		{"no artifact", func(c *Catalog) { c.Runtimes[0].Artifacts = nil }},
		{"duplicate platform", func(c *Catalog) {
			c.Runtimes[0].Artifacts = append(c.Runtimes[0].Artifacts, c.Runtimes[0].Artifacts[0])
		}},
		{"artifact path", func(c *Catalog) { c.Runtimes[0].Artifacts[0].File = "../suite.exe" }},
		{"reserved filename", func(c *Catalog) { c.Runtimes[0].Artifacts[0].File = "CON.exe" }},
		{"filename collision", func(c *Catalog) { c.Runtimes[0].Artifacts[0].SignatureFile = "SUITE.JSON" }},
		{"digest", func(c *Catalog) { c.Runtimes[0].Artifacts[0].SHA256 = "bad" }},
		{"size", func(c *Catalog) { c.Runtimes[0].Artifacts[0].Size = 0 }},
		{"signature", func(c *Catalog) { c.Runtimes[0].Artifacts[0].SignatureFile = "suite.json" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validCatalog()
			tt.change(&c)
			if err := c.Validate(); err == nil {
				t.Fatal("expected invalid catalog")
			}
		})
	}
}
