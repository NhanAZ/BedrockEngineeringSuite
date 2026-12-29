package captureimport

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

const FrameSchema = "bedrockdebugproxy.import.frame.v1"

type FrameFormat string

const (
	FramePCAP   FrameFormat = "pcap"
	FramePCAPNG FrameFormat = "pcapng"
)

// FrameTimestamp retains the source clock without rounding to nanoseconds.
// One tick is Base^-Exponent seconds, and OffsetSeconds is added to the
// resulting Unix time. A nil timestamp means the source supplied none.
type FrameTimestamp struct {
	Ticks         uint64 `json:"ticks,string"`
	Base          uint8  `json:"base"`
	Exponent      uint8  `json:"exponent"`
	OffsetSeconds int64  `json:"offset_seconds,string"`
}

// FrameMetadata describes bytes in the original file. Offsets are absolute
// byte offsets from its start. Record is the one-based packet order in the
// file. Section and interface IDs are scoped to the PCAPNG section.
type FrameMetadata struct {
	Format            FrameFormat     `json:"format"`
	SourceSHA256      string          `json:"source_sha256"`
	SourceSize        uint64          `json:"source_size,string"`
	Record            uint64          `json:"record,string"`
	SourceOffset      uint64          `json:"source_offset,string"`
	DataOffset        uint64          `json:"data_offset,string"`
	LinkType          uint32          `json:"link_type"`
	LinkTypeWord      *uint32         `json:"link_type_word,omitempty"`
	Section           *uint32         `json:"section,omitempty"`
	InterfaceID       *uint32         `json:"interface_id,omitempty"`
	InterfaceImplicit bool            `json:"interface_implicit,omitempty"`
	BlockType         *uint32         `json:"block_type,omitempty"`
	DropsCount        *uint16         `json:"drops_count,omitempty"`
	SnapshotLength    *uint32         `json:"snapshot_length,omitempty"`
	Timestamp         *FrameTimestamp `json:"timestamp,omitempty"`
	OriginalLength    uint32          `json:"original_length"`
}

// FrameRecord carries the exact captured link-layer bytes, without adding
// headers. Bytes exclude container alignment padding.
type FrameRecord struct {
	FrameMetadata
	Bytes []byte `json:"-"`
}

// CaptureRecord references the import.source event and stores the frame as a
// separate blob. The recorder copies the bytes when the record is submitted.
// The event clock remains the recorder clock, and source time is retained
// verbatim as ticks in the metadata.
func (f FrameRecord) CaptureRecord(sourceSequence uint64) (capture.Record, error) {
	var empty capture.Record
	if sourceSequence == 0 || f.Record == 0 {
		return empty, errors.New("source sequence and frame record must be nonzero")
	}
	digest, err := hex.DecodeString(f.SourceSHA256)
	if err != nil || len(digest) != 32 || strings.ToLower(f.SourceSHA256) != f.SourceSHA256 {
		return empty, errors.New("source SHA-256 must be 64 lowercase hexadecimal characters")
	}
	if len(f.Bytes) > maxRecord {
		return empty, errors.New("captured frame exceeds 16 MiB")
	}
	if f.SourceOffset >= f.DataOffset || f.DataOffset > f.SourceSize ||
		uint64(len(f.Bytes)) > f.SourceSize-f.DataOffset {
		return empty, errors.New("frame offsets are outside the source file")
	}
	if f.LinkType > 65535 {
		return empty, errors.New("link type exceeds 16 bits")
	}
	switch f.Format {
	case FramePCAP:
		if f.LinkTypeWord == nil || f.SnapshotLength == nil || *f.LinkTypeWord&0xffff != f.LinkType ||
			f.Section != nil || f.InterfaceID != nil || f.BlockType != nil || f.DropsCount != nil || f.InterfaceImplicit || f.Timestamp == nil {
			return empty, errors.New("invalid classic PCAP frame metadata")
		}
		if f.Timestamp.Base != 10 || (f.Timestamp.Exponent != 6 && f.Timestamp.Exponent != 9) || f.Timestamp.OffsetSeconds != 0 {
			return empty, errors.New("invalid classic PCAP timestamp resolution")
		}
	case FramePCAPNG:
		if f.Section == nil || f.InterfaceID == nil || f.BlockType == nil || f.SnapshotLength == nil || f.LinkTypeWord != nil ||
			(f.InterfaceImplicit && *f.InterfaceID != 0) {
			return empty, errors.New("invalid PCAPNG frame metadata")
		}
		switch *f.BlockType {
		case 3: // Simple Packet Block uses the first interface and has no timestamp.
			if !f.InterfaceImplicit || f.Timestamp != nil || f.DropsCount != nil {
				return empty, errors.New("invalid PCAPNG simple packet metadata")
			}
		case 2, 6: // Packet and Enhanced Packet Blocks have explicit IDs and timestamps.
			if f.InterfaceImplicit || f.Timestamp == nil || (*f.BlockType == 6 && f.DropsCount != nil) {
				return empty, errors.New("invalid PCAPNG packet block metadata")
			}
		default:
			return empty, errors.New("unsupported PCAPNG packet block type")
		}
		if f.Timestamp != nil && ((f.Timestamp.Base != 2 && f.Timestamp.Base != 10) || f.Timestamp.Exponent > 127) {
			return empty, errors.New("invalid PCAPNG timestamp resolution")
		}
	default:
		return empty, fmt.Errorf("unsupported frame format %q", f.Format)
	}
	// #nosec G115 -- the 16 MiB limit above makes this conversion safe.
	captured := uint32(len(f.Bytes))
	metadata := struct {
		Schema string `json:"schema"`
		FrameMetadata
		CapturedLength     uint32 `json:"captured_length"`
		Truncated          bool   `json:"truncated"`
		LengthInconsistent bool   `json:"length_inconsistent"`
	}{FrameSchema, f.FrameMetadata, captured, captured < f.OriginalLength, captured > f.OriginalLength}
	data, err := json.Marshal(metadata)
	if err != nil {
		return empty, err
	}
	raw := f.Bytes
	if raw == nil {
		raw = []byte{}
	}
	return capture.Record{
		Event: capture.Event{Kind: "import.frame", Direction: capture.DirectionUnknown,
			Channel: string(f.Format), ParentSequence: &sourceSequence, Data: data},
		Raw: raw, MediaType: "application/octet-stream", Representation: "link_layer_frame",
	}, nil
}
