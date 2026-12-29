package bedrockprofile

import "strconv"

// Provenance identifies the decoder selected for a live session. An empty
// decoder revision means the build could not establish an immutable revision.
type Provenance struct {
	ProfileID       string `json:"profile_id"`
	GameVersion     string `json:"game_version"`
	Protocol        int32  `json:"protocol"`
	RuntimeID       string `json:"runtime_id,omitempty"`
	DecoderRevision string `json:"decoder_revision,omitempty"`
}

// CaptureValues uses the existing extensible v1 manifest options.
func (p Provenance) CaptureValues() map[string]string {
	values := map[string]string{
		"bedrock_profile_id": p.ProfileID, "game_version": p.GameVersion,
		"protocol_id": strconv.FormatInt(int64(p.Protocol), 10),
	}
	if p.RuntimeID != "" {
		values["suite_runtime_id"] = p.RuntimeID
	}
	if p.DecoderRevision != "" {
		values["decoder_revision"] = p.DecoderRevision
	}
	return values
}

// ProvenanceFromValues reads only recorded profile metadata. Older captures
// without it remain readable and are not assigned a guessed profile.
func ProvenanceFromValues(values map[string]string) (Provenance, bool) {
	n, err := strconv.ParseInt(values["protocol_id"], 10, 32)
	p := Provenance{
		ProfileID: values["bedrock_profile_id"], GameVersion: values["game_version"],
		Protocol: int32(n), RuntimeID: values["suite_runtime_id"], DecoderRevision: values["decoder_revision"],
	}
	return p, err == nil && n > 0 && p.ProfileID != "" && p.GameVersion != ""
}
