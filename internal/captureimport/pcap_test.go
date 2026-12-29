package captureimport

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

type testPCAPFrame struct {
	seconds, fraction, original uint32
	raw                         []byte
}

func testPCAP(order binary.ByteOrder, nano bool, link uint32, frames ...testPCAPFrame) []byte {
	var header [24]byte
	magic := uint32(0xa1b2c3d4)
	if nano {
		magic = 0xa1b23c4d
	}
	order.PutUint32(header[:4], magic)
	order.PutUint16(header[4:6], 2)
	order.PutUint16(header[6:8], 4)
	order.PutUint32(header[16:20], math.MaxUint32)
	order.PutUint32(header[20:24], link)
	output := append([]byte(nil), header[:]...)
	for _, frame := range frames {
		var record [16]byte
		order.PutUint32(record[:4], frame.seconds)
		order.PutUint32(record[4:8], frame.fraction)
		// #nosec G115 -- test fixtures are bounded by the test's small byte slices.
		order.PutUint32(record[8:12], uint32(len(frame.raw)))
		order.PutUint32(record[12:16], frame.original)
		output = append(output, record[:]...)
		output = append(output, frame.raw...)
	}
	return output
}

func TestClassicPCAPImport(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, nano := range []bool{false, true} {
			frames := []testPCAPFrame{
				{seconds: 1700000000, fraction: 123456, original: 7, raw: []byte{0, 0xff, 1}},
				{seconds: 1699999999, fraction: 123, original: 1, raw: []byte{0x80, 0x42}},
				{seconds: 1700000001, original: 0, raw: []byte{}},
			}
			input := testPCAP(order, nano, 0x2400fde8, frames...)
			dir := t.TempDir()
			path, root := filepath.Join(dir, "source.pcap"), filepath.Join(dir, "capture")
			if err := os.WriteFile(path, input, 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := Import(t.Context(), "pcap", path, root)
			if err != nil || result.Packets != len(frames) || result.ClockAdjustments != 1 || result.HeaderErrors != 0 {
				t.Fatalf("import %v nano=%t: %+v, %v", order, nano, result, err)
			}
			digest := sha256.Sum256(input)
			if result.SHA != hex.EncodeToString(digest[:]) {
				t.Fatal("source digest mismatch")
			}
			cursor, err := capture.OpenCursor(root)
			if err != nil {
				t.Fatal(err)
			}
			var events []capture.Event
			manifest, _, err := cursor.Scan(t.Context(), 0, func(e capture.Event) bool {
				events = append(events, e)
				return true
			})
			if closeErr := cursor.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if err != nil || len(events) != 4 || manifest.Options.Values["source_version"] != "2.4" {
				t.Fatalf("capture: %d events, %+v, %v", len(events), manifest.Options.Values, err)
			}
			wantOrder := "little"
			if order == binary.BigEndian {
				wantOrder = "big"
			}
			if manifest.Options.Values["source_byte_order"] != wantOrder {
				t.Fatal("missing byte order")
			}
			offset := uint64(24)
			for i, frame := range frames {
				event := events[i+1]
				var meta struct {
					FrameMetadata
					CapturedLength     uint32 `json:"captured_length"`
					Truncated          bool   `json:"truncated"`
					LengthInconsistent bool   `json:"length_inconsistent"`
				}
				if err := json.Unmarshal(event.Data, &meta); err != nil {
					t.Fatal(err)
				}
				exp, scale := uint8(6), uint64(1000000)
				if nano {
					exp, scale = 9, 1000000000
				}
				if event.Kind != "import.frame" || event.ParentSequence == nil || *event.ParentSequence != 1 ||
					meta.SourceSHA256 != result.SHA || meta.SourceSize != uint64(len(input)) ||
					meta.Record != uint64(i+1) || meta.SourceOffset != offset || meta.DataOffset != offset+16 ||
					meta.LinkType != 65000 || meta.LinkTypeWord == nil || *meta.LinkTypeWord != 0x2400fde8 ||
					meta.Timestamp == nil || meta.Timestamp.Base != 10 || meta.Timestamp.Exponent != exp ||
					meta.Timestamp.Ticks != uint64(frame.seconds)*scale+uint64(frame.fraction) ||
					meta.Truncated != (i == 0) || meta.LengthInconsistent != (i == 1) || event.Blob == nil {
					t.Fatalf("frame %d: %+v, event %+v", i, meta, event)
				}
				// #nosec G304 -- The path is confined to the newly created test capture.
				blob, err := os.OpenInRoot(root, filepath.FromSlash(event.Blob.Path))
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(blob)
				closeErr := blob.Close()
				if err != nil || closeErr != nil || !bytes.Equal(raw, frame.raw) {
					t.Fatalf("frame bytes %x, %v, %v", raw, err, closeErr)
				}
				offset += 16 + uint64(len(frame.raw))
			}
		}
	}
}

func TestClassicPCAPRejectsMalformedInput(t *testing.T) {
	valid := testPCAP(binary.LittleEndian, false, 1, testPCAPFrame{seconds: 1, original: 2, raw: []byte{1, 2}})
	for name, mutate := range map[string]func([]byte) []byte{
		"short global":  func(b []byte) []byte { return b[:20] },
		"magic":         func(b []byte) []byte { b[0] = 0; return b },
		"version":       func(b []byte) []byte { b[6] = 3; return b },
		"zero snaplen":  func(b []byte) []byte { clear(b[16:20]); return b },
		"fraction":      func(b []byte) []byte { binary.LittleEndian.PutUint32(b[28:32], 1000000); return b },
		"snapshot":      func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:20], 1); return b },
		"oversized":     func(b []byte) []byte { binary.LittleEndian.PutUint32(b[32:36], maxRecord+1); return b },
		"short record":  func(b []byte) []byte { return b[:35] },
		"short frame":   func(b []byte) []byte { return b[:len(b)-1] },
		"trailing byte": func(b []byte) []byte { return append(b, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := mutate(bytes.Clone(valid))
			dir := t.TempDir()
			path, root := filepath.Join(dir, "bad.pcap"), filepath.Join(dir, "capture")
			if err := os.WriteFile(path, bad, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Import(t.Context(), "pcap", path, root); err == nil {
				t.Fatal("malformed input accepted")
			}
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatalf("destination created on preflight failure: %v", err)
			}
		})
	}
}

type repeatPCAPRecord struct {
	record []byte
	left   int
	offset int
}

func (r *repeatPCAPRecord) Read(p []byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.record[r.offset:])
	r.offset += n
	if r.offset == len(r.record) {
		r.offset = 0
		r.left--
	}
	return n, nil
}

func TestClassicPCAPStreamsLargeInput(t *testing.T) {
	header := testPCAP(binary.BigEndian, true, 1)
	one := testPCAP(binary.BigEndian, true, 1, testPCAPFrame{seconds: 1, original: 1024, raw: make([]byte, 1024)})
	input := io.MultiReader(bytes.NewReader(header), &repeatPCAPRecord{record: one[24:], left: 20000})
	meta, err := scan(t.Context(), input, "pcap", nil)
	if err != nil || meta.count != 20000 {
		t.Fatalf("streamed capture: %+v, %v", meta, err)
	}
}
