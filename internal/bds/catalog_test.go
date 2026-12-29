package bds

import (
	"encoding/json"
	"strings"
	"testing"
)

func fixtureBuild(platform Platform, channel Channel) Build {
	version := "1.2.3.04"
	return Build{
		Version: version, Platform: platform, Channel: channel,
		DownloadURL:  "https://www.minecraft.net/bedrockdedicatedserver/" + buildDirectory(platform, channel) + "/bedrock-server-" + version + ".zip",
		ExpectedSize: 100,
		Source:       Source{Kind: "official_links", URL: officialLinks, Revision: strings.Repeat("a", 64)},
	}
}

func TestCatalogRoundTripAndExactSelection(t *testing.T) {
	catalog := Catalog{Schema: CatalogSchema, Builds: []Build{
		fixtureBuild(Linux, Stable), fixtureBuild(Windows, Stable),
		fixtureBuild(Linux, Preview), fixtureBuild(Windows, Preview),
	}}
	data, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadCatalog(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	build, err := got.Select("1.2.3.04", Preview, Windows)
	if err != nil || build != catalog.Builds[3] {
		t.Fatalf("selection = %+v, %v", build, err)
	}
	if _, err := got.Select("1.2.3.4", Preview, Windows); err == nil {
		t.Fatal("version spelling must be exact")
	}
}

func TestBuildRejectsContradictoryMetadata(t *testing.T) {
	valid := fixtureBuild(Linux, Stable)
	community := valid
	community.Source = Source{Kind: "community_catalog",
		Revision: strings.Repeat("b", 40),
		URL:      "https://raw.githubusercontent.com/Bedrock-OSS/BDS-Versions/" + strings.Repeat("b", 40) + "/linux/1.2.3.04.json"}
	community.SourceSHA1 = strings.Repeat("c", 40)
	if err := community.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Build){
		"version":             func(b *Build) { b.Version = "../1.2.3.4" },
		"platform":            func(b *Build) { b.Platform = "darwin" },
		"channel":             func(b *Build) { b.Channel = Preview },
		"host":                func(b *Build) { b.DownloadURL = "https://example.org/file.zip" },
		"url version":         func(b *Build) { b.DownloadURL = strings.ReplaceAll(b.DownloadURL, "1.2.3.04", "1.2.3.4") },
		"size":                func(b *Build) { b.ExpectedSize = 0 },
		"size limit":          func(b *Build) { b.ExpectedSize = maxBuildBytes + 1 },
		"revision":            func(b *Build) { b.Source.Revision = "main" },
		"source":              func(b *Build) { b.Source.URL = "https://example.org" },
		"unsupported source":  func(b *Build) { b.Source.Kind = "unknown" },
		"unreported checksum": func(b *Build) { b.SourceSHA1 = strings.Repeat("c", 40) },
	} {
		t.Run(name, func(t *testing.T) {
			b := valid
			mutate(&b)
			if err := b.Validate(); err == nil {
				t.Fatalf("accepted %+v", b)
			}
		})
	}
	community.SourceSHA1 = "bad"
	if err := community.Validate(); err == nil {
		t.Fatal("invalid checksum accepted")
	}
}

func TestReadCatalogRejectsAmbiguousOrOversizedInput(t *testing.T) {
	valid := Catalog{Schema: CatalogSchema, Builds: []Build{fixtureBuild(Linux, Stable)}}
	data, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		`{"schema":"a","Schema":"b","builds":[]}`,
		strings.Replace(string(data), `"version":`, `"version":"1.0.0.0","version":`, 1),
		strings.Replace(string(data), `"builds":`, `"extra":true,"builds":`, 1),
		string(data) + "{}",
		strings.Repeat(" ", maxCatalogBytes+1),
		`{"schema":"wrong","builds":[]}`,
	} {
		if _, err := ReadCatalog(strings.NewReader(input)); err == nil {
			t.Fatal("accepted invalid catalog")
		}
	}
	valid.Builds = append(valid.Builds, valid.Builds[0])
	if err := valid.Validate(); err == nil {
		t.Fatal("duplicate build accepted")
	}
}
