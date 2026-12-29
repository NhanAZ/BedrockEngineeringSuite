// Package bds manages local, versioned Bedrock Dedicated Server test builds.
package bds

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const (
	CatalogSchema   = "bedrock-engineering-suite.bds-catalog.v1"
	maxCatalogBytes = 1 << 20
	maxBuildBytes   = 1 << 30
	officialLinks   = "https://net-secondary.web.minecraft-services.net/api/v1.0/download/links"
)

type Channel string
type Platform string

const (
	Stable  Channel  = "stable"
	Preview Channel  = "preview"
	Linux   Platform = "linux"
	Windows Platform = "windows"
)

// Source identifies the metadata used to discover a build. A revision is the
// SHA-256 of the official links response or a pinned community Git commit.
// Validation checks the shape of provenance, not the authenticity of its bytes.
type Source struct {
	Kind     string `json:"kind"`
	URL      string `json:"url"`
	Revision string `json:"revision"`
}

type Build struct {
	Version      string   `json:"version"`
	Channel      Channel  `json:"channel"`
	Platform     Platform `json:"platform"`
	DownloadURL  string   `json:"download_url"`
	Source       Source   `json:"source"`
	ExpectedSize int64    `json:"expected_size"`
	SourceSHA1   string   `json:"source_sha1,omitempty"`
	SourceSHA256 string   `json:"source_sha256,omitempty"`
}

type Catalog struct {
	Schema string  `json:"schema"`
	Builds []Build `json:"builds"`
}

var buildVersion = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,4}){3}$`)

func validDigest(s string, size int) bool {
	if len(s) != size || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func buildDirectory(platform Platform, channel Channel) string {
	switch {
	case platform == Linux && channel == Stable:
		return "bin-linux"
	case platform == Windows && channel == Stable:
		return "bin-win"
	case platform == Linux && channel == Preview:
		return "bin-linux-preview"
	case platform == Windows && channel == Preview:
		return "bin-win-preview"
	default:
		return ""
	}
}

// Validate checks consistency and restricts downloads to the official URL
// for the exact version, channel and platform. It does not fetch anything.
func (c Catalog) Validate() error {
	if c.Schema != CatalogSchema || len(c.Builds) == 0 || len(c.Builds) > 1024 {
		return fmt.Errorf("invalid BDS catalog schema or build count")
	}
	seen := make(map[string]bool, len(c.Builds))
	for i, b := range c.Builds {
		if err := b.Validate(); err != nil {
			return fmt.Errorf("BDS build %d: %w", i, err)
		}
		key := b.Version + "/" + string(b.Channel) + "/" + string(b.Platform)
		if seen[key] {
			return fmt.Errorf("duplicate BDS build %s", key)
		}
		seen[key] = true
	}
	return nil
}

func (b Build) Validate() error {
	dir := buildDirectory(b.Platform, b.Channel)
	if !buildVersion.MatchString(b.Version) || dir == "" {
		return fmt.Errorf("invalid BDS version, channel or platform")
	}
	expectedURL := "https://www.minecraft.net/bedrockdedicatedserver/" + dir + "/bedrock-server-" + b.Version + ".zip"
	if b.DownloadURL != expectedURL {
		return fmt.Errorf("download URL does not match the official BDS build")
	}
	if b.ExpectedSize <= 0 || b.ExpectedSize > maxBuildBytes {
		return fmt.Errorf("invalid expected BDS archive size")
	}
	if b.SourceSHA1 != "" && !validDigest(b.SourceSHA1, 40) ||
		b.SourceSHA256 != "" && !validDigest(b.SourceSHA256, 64) {
		return fmt.Errorf("invalid source checksum")
	}
	switch b.Source.Kind {
	case "official_links":
		if b.Source.URL != officialLinks || !validDigest(b.Source.Revision, 64) {
			return fmt.Errorf("official links source needs the response URL and SHA-256")
		}
		if b.SourceSHA1 != "" || b.SourceSHA256 != "" {
			return fmt.Errorf("official links response does not supply archive checksums")
		}
	case "community_catalog":
		channelDir := string(b.Platform)
		if b.Channel == Preview {
			channelDir += "_preview"
		}
		expected := "https://raw.githubusercontent.com/Bedrock-OSS/BDS-Versions/" +
			b.Source.Revision + "/" + channelDir + "/" + b.Version + ".json"
		if !validDigest(b.Source.Revision, 40) || b.Source.URL != expected {
			return fmt.Errorf("community source needs a pinned matching record")
		}
	default:
		return fmt.Errorf("unknown BDS metadata source kind")
	}
	return nil
}

// ReadCatalog accepts one bounded JSON document with unique keys.
func ReadCatalog(r io.Reader) (Catalog, error) {
	var c Catalog
	data, err := io.ReadAll(io.LimitReader(r, maxCatalogBytes+1))
	if err != nil || len(data) > maxCatalogBytes {
		return c, fmt.Errorf("read BDS catalog or size limit exceeded")
	}
	keys := json.NewDecoder(bytes.NewReader(data))
	if err := uniqueKeys(keys, 0); err != nil {
		return c, fmt.Errorf("invalid BDS catalog JSON: %w", err)
	}
	if _, err := keys.Token(); err != io.EOF {
		return c, fmt.Errorf("unexpected trailing BDS catalog data")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return c, fmt.Errorf("decode BDS catalog: %w", err)
	}
	return c, c.Validate()
}

func uniqueKeys(d *json.Decoder, depth int) error {
	if depth > 16 {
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
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			name = strings.ToLower(name)
			if !ok || seen[name] {
				return fmt.Errorf("duplicate or invalid key %v", key)
			}
			seen[name] = true
			if err := uniqueKeys(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := uniqueKeys(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter")
	}
	_, err = d.Token()
	return err
}

// Select returns an exact build after validating the entire catalog.
func (c Catalog) Select(version string, channel Channel, platform Platform) (Build, error) {
	if err := c.Validate(); err != nil {
		return Build{}, err
	}
	for _, b := range c.Builds {
		if b.Version == version && b.Channel == channel && b.Platform == platform {
			return b, nil
		}
	}
	return Build{}, fmt.Errorf("BDS build %s/%s/%s not found", version, channel, platform)
}
