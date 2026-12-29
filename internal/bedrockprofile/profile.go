// Package bedrockprofile defines the version catalog shared by suite interfaces.
package bedrockprofile

import (
	"fmt"
	"regexp"
	"strings"
)

// Schema identifies the catalog format. Changes to its meaning require a new schema.
const Schema = "bedrock-engineering-suite.profiles.v1"

type Channel string

const (
	Stable  Channel = "stable"
	Preview Channel = "preview"
)

type Support string

const (
	Supported    Support = "supported"
	SecurityOnly Support = "security-only"
	Archived     Support = "archived"
)

// Catalog maps exact game versions to suite runtimes. Several profiles may
// reference the same runtime when their wire compatibility has been verified.
type Catalog struct {
	Schema   string    `json:"schema"`
	Profiles []Profile `json:"profiles"`
	Runtimes []Runtime `json:"runtimes"`
}

// Profile is the user-facing selection. Protocol is descriptive metadata.
type Profile struct {
	ID          string   `json:"id"`
	GameVersion string   `json:"game_version"`
	Channel     Channel  `json:"channel"`
	Protocol    int32    `json:"protocol"`
	RuntimeID   string   `json:"runtime_id"`
	Features    []string `json:"features"`
	Support     Support  `json:"support"`
}

// Runtime describes one suite build and the platforms on which it is available.
type Runtime struct {
	ID              string     `json:"id"`
	Protocol        int32      `json:"protocol"`
	DecoderRevision string     `json:"decoder_revision"`
	Artifacts       []Artifact `json:"artifacts"`
}

// Artifact describes a platform build and its signed metadata. File names are
// relative names, never paths. Structural validation does not verify signatures.
type Artifact struct {
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	File          string `json:"file"`
	Size          int64  `json:"size"`
	SHA256        string `json:"sha256"`
	ManifestFile  string `json:"manifest_file"`
	SignatureFile string `json:"signature_file"`
}

var (
	idPattern       = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,94}[a-z0-9])?$`)
	platformPattern = regexp.MustCompile(`^[a-z0-9]+$`)
	versionPattern  = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*))?$`)
	revisionPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	digestPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	filePattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)
)

func safeFileName(name string) bool {
	if !filePattern.MatchString(name) || strings.HasSuffix(name, ".") {
		return false
	}
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5",
		"COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5",
		"LPT6", "LPT7", "LPT8", "LPT9":
		return false
	}
	return true
}

// Validate checks catalog structure and references. Artifact authenticity must
// be checked separately against the suite's trusted publisher policy.
func (c Catalog) Validate() error {
	if c.Schema != Schema {
		return fmt.Errorf("unsupported profile catalog schema %q", c.Schema)
	}
	if len(c.Profiles) == 0 || len(c.Runtimes) == 0 {
		return fmt.Errorf("profile catalog requires profiles and runtimes")
	}
	runtimes := make(map[string]Runtime, len(c.Runtimes))
	for _, r := range c.Runtimes {
		if !idPattern.MatchString(r.ID) || r.Protocol <= 0 || !revisionPattern.MatchString(r.DecoderRevision) {
			return fmt.Errorf("invalid runtime identity, protocol or decoder revision for %q", r.ID)
		}
		if _, exists := runtimes[r.ID]; exists {
			return fmt.Errorf("duplicate runtime %q", r.ID)
		}
		if len(r.Artifacts) == 0 {
			return fmt.Errorf("runtime %q has no artifacts", r.ID)
		}
		platforms := make(map[string]bool, len(r.Artifacts))
		for _, a := range r.Artifacts {
			platform := a.OS + "/" + a.Arch
			if !platformPattern.MatchString(a.OS) || !platformPattern.MatchString(a.Arch) || platforms[platform] {
				return fmt.Errorf("invalid or duplicate platform %q for runtime %q", platform, r.ID)
			}
			platforms[platform] = true
			if a.Size <= 0 || a.Size > maxRuntimeBytes || !digestPattern.MatchString(a.SHA256) ||
				!safeFileName(a.File) || !safeFileName(a.ManifestFile) ||
				!safeFileName(a.SignatureFile) || strings.EqualFold(a.File, a.ManifestFile) ||
				strings.EqualFold(a.File, a.SignatureFile) || strings.EqualFold(a.ManifestFile, a.SignatureFile) {
				return fmt.Errorf("invalid artifact metadata for runtime %q on %s", r.ID, platform)
			}
		}
		runtimes[r.ID] = r
	}
	ids, versions := map[string]bool{}, map[string]bool{}
	for _, p := range c.Profiles {
		if !idPattern.MatchString(p.ID) || p.ID[0] < 'a' || p.ID[0] > 'z' || !versionPattern.MatchString(p.GameVersion) ||
			(p.Channel != Stable && p.Channel != Preview) ||
			(p.Support != Supported && p.Support != SecurityOnly && p.Support != Archived) {
			return fmt.Errorf("invalid profile metadata for %q", p.ID)
		}
		if p.ID != string(p.Channel)+"-"+p.GameVersion {
			return fmt.Errorf("profile ID %q does not match its channel and game version", p.ID)
		}
		version := string(p.Channel) + "/" + p.GameVersion
		if ids[p.ID] || versions[version] {
			return fmt.Errorf("duplicate profile ID or game version %q", p.ID)
		}
		ids[p.ID], versions[version] = true, true
		r, ok := runtimes[p.RuntimeID]
		if !ok || p.Protocol != r.Protocol {
			return fmt.Errorf("profile %q references a missing or incompatible runtime", p.ID)
		}
		features := make(map[string]bool, len(p.Features))
		for _, feature := range p.Features {
			if !idPattern.MatchString(feature) || features[feature] {
				return fmt.Errorf("invalid or duplicate feature %q in profile %q", feature, p.ID)
			}
			features[feature] = true
		}
	}
	return nil
}
