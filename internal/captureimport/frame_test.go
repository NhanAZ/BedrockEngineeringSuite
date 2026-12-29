package captureimport

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func TestFrameRecordPreservesSourceEvidence(t *testing.T) {
	source := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 0xff, 0, 0x80, 0x42}
	digest := sha256.Sum256(source)
	section, iface, block, snap := uint32(2), uint32(7), uint32(6), uint32(4)
	frame := FrameRecord{FrameMetadata: FrameMetadata{
		Format: FramePCAPNG, SourceSHA256: hex.EncodeToString(digest[:]), SourceSize: uint64(len(source)),
		Record: 8, SourceOffset: 4, DataOffset: 12, LinkType: 65000,
		Section: &section, InterfaceID: &iface, BlockType: &block, SnapshotLength: &snap,
		Timestamp:      &FrameTimestamp{Ticks: 9007199254740993, Base: 2, Exponent: 127, OffsetSeconds: -123},
		OriginalLength: 12,
	}, Bytes: source[12:]}
	record, err := frame.CaptureRecord(1)
	if err != nil {
		t.Fatal(err)
	}
	if record.Event.Kind != "import.frame" || record.Event.Packet != nil ||
		record.Event.Direction != capture.DirectionUnknown || record.Event.ParentSequence == nil ||
		*record.Event.ParentSequence != 1 || !bytes.Equal(record.Raw, source[12:]) {
		t.Fatalf("frame record = %+v", record)
	}
	var meta struct {
		Schema string `json:"schema"`
		FrameMetadata
		CapturedLength     uint32 `json:"captured_length"`
		Truncated          bool   `json:"truncated"`
		LengthInconsistent bool   `json:"length_inconsistent"`
	}
	if err := json.Unmarshal(record.Event.Data, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Schema != FrameSchema || meta.CapturedLength != 4 || !meta.Truncated || meta.LengthInconsistent ||
		meta.LinkType != 65000 || meta.Timestamp == nil || *meta.Timestamp != *frame.Timestamp ||
		meta.SourceSHA256 != frame.SourceSHA256 || meta.SourceOffset != 4 || meta.DataOffset != 12 {
		t.Fatalf("metadata = %+v", meta)
	}
	root := filepath.Join(t.TempDir(), "capture")
	recorder, err := capture.New(root, capture.Options{CaptureID: "frame-test"})
	if err != nil {
		t.Fatal(err)
	}
	event, err := recorder.Record(t.Context(), record)
	if err != nil {
		t.Fatal(err)
	}
	if err := recorder.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	if event.Blob == nil || event.Blob.Representation != "link_layer_frame" {
		t.Fatalf("missing frame blob: %+v", event.Blob)
	}
	// #nosec G304 -- The blob path is confined to the newly created test capture.
	blob, err := os.OpenInRoot(root, filepath.FromSlash(event.Blob.Path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blob.Close() }()
	raw, err := io.ReadAll(blob)
	if err != nil || !bytes.Equal(raw, source[12:]) {
		t.Fatalf("stored frame = %x, %v", raw, err)
	}
}

func TestFrameRecordFormatsAndInvalidMetadata(t *testing.T) {
	word, snap, section, iface, simple, enhanced := uint32(0x24000001), uint32(65535), uint32(0), uint32(0), uint32(3), uint32(6)
	base := FrameRecord{FrameMetadata: FrameMetadata{
		Format: FramePCAP, SourceSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		SourceSize: 64, Record: 1, SourceOffset: 24, DataOffset: 40, LinkType: 1, LinkTypeWord: &word,
		SnapshotLength: &snap, Timestamp: &FrameTimestamp{Ticks: 123456789, Base: 10, Exponent: 9},
		OriginalLength: 1,
	}, Bytes: []byte{1, 2}}
	record, err := base.CaptureRecord(1)
	if err != nil {
		t.Fatal(err)
	}
	var flags struct {
		Truncated          bool `json:"truncated"`
		LengthInconsistent bool `json:"length_inconsistent"`
	}
	if err := json.Unmarshal(record.Event.Data, &flags); err != nil || flags.Truncated || !flags.LengthInconsistent {
		t.Fatalf("original length inconsistency not retained: %+v, %v", flags, err)
	}
	ng := base
	ng.Format, ng.LinkTypeWord = FramePCAPNG, nil
	ng.Section, ng.InterfaceID, ng.BlockType = &section, &iface, &simple
	ng.InterfaceImplicit, ng.Timestamp, ng.Bytes = true, nil, nil
	if record, err := ng.CaptureRecord(1); err != nil || record.Raw == nil || len(record.Raw) != 0 {
		t.Fatalf("simple packet with no timestamp or bytes: %+v, %v", record, err)
	}
	for _, mutate := range []func(*FrameRecord){
		func(f *FrameRecord) { f.SourceSHA256 = "bad" },
		func(f *FrameRecord) { f.Record = 0 },
		func(f *FrameRecord) { f.SourceOffset = f.DataOffset },
		func(f *FrameRecord) { f.SourceSize = f.DataOffset + 1 },
		func(f *FrameRecord) { f.LinkType = 2 },
		func(f *FrameRecord) { f.Timestamp = nil },
		func(f *FrameRecord) { f.Timestamp = &FrameTimestamp{Base: 10, Exponent: 7} },
		func(f *FrameRecord) { f.Format = "unknown" },
	} {
		frame := base
		mutate(&frame)
		if _, err := frame.CaptureRecord(1); err == nil {
			t.Fatalf("invalid classic frame accepted: %+v", frame)
		}
	}
	for _, mutate := range []func(*FrameRecord){
		func(f *FrameRecord) { f.InterfaceID = nil },
		func(f *FrameRecord) { f.InterfaceImplicit = false },
		func(f *FrameRecord) { f.BlockType = &enhanced },
		func(f *FrameRecord) { f.Timestamp = &FrameTimestamp{Base: 3, Exponent: 1} },
	} {
		frame := ng
		mutate(&frame)
		if _, err := frame.CaptureRecord(1); err == nil {
			t.Fatalf("invalid PCAPNG frame accepted: %+v", frame)
		}
	}
	if _, err := base.CaptureRecord(0); err == nil {
		t.Fatal("missing source reference accepted")
	}
}
