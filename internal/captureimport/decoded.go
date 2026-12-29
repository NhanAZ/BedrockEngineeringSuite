package captureimport

import (
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

// SelectedBTCPProfile recognizes the explicit local override, never a protocol
// inferred from a foreign container or an imported generator name alone.
func SelectedBTCPProfile(m capture.Manifest) bool {
	p := bedrockprofile.BundledProfile()
	v := m.Options.Values
	revision := v["decoder_revision"]
	_, err := hex.DecodeString(revision)
	return m.Generator.Name == "bedrock-engineering-suite-import" &&
		v["source_format"] == "pcap2" && v["decode_profile_override"] == p.ID &&
		v["bedrock_profile_id"] == p.ID && v["game_version"] == p.GameVersion &&
		v["protocol_id"] == strconv.Itoa(int(p.Protocol)) &&
		(len(revision) == 40 || len(revision) == 64) && err == nil && revision == strings.ToLower(revision)
}

// DecodedPairs matches only the adjacent raw/derived records written by the
// importer. A missing or conflicting relationship is never inferred.
type DecodedPairs struct{ raw *capture.Event }

func (p *DecodedPairs) Observe(e capture.Event) (capture.Event, bool) {
	raw := p.raw
	p.raw = nil
	if e.Kind == "packet.raw" && e.Packet != nil && e.Blob != nil && e.Blob.Representation == "packet_payload" {
		copy := e
		p.raw = &copy
		return capture.Event{}, false
	}
	if raw == nil || !MatchesDecodedPair(*raw, e) {
		return capture.Event{}, false
	}
	return *raw, true
}

func MatchesDecodedPair(raw, derived capture.Event) bool {
	return raw.Kind == "packet.raw" && raw.Packet != nil && raw.Blob != nil &&
		raw.Blob.Representation == "packet_payload" && derived.ParentSequence != nil &&
		*derived.ParentSequence == raw.Sequence && derived.Sequence == raw.Sequence+1 &&
		derived.Packet != nil && derived.Packet.ID == raw.Packet.ID &&
		derived.Direction == raw.Direction && derived.Channel == raw.Channel && derived.CaptureID == raw.CaptureID &&
		(derived.Kind == "packet.decoded" || derived.Kind == "packet.decode_error" || derived.Kind == "packet.unknown")
}
