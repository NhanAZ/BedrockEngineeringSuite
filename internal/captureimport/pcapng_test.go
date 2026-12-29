package captureimport

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func ngTest32(order binary.ByteOrder, value uint32) []byte {
	var b [4]byte
	order.PutUint32(b[:], value)
	return b[:]
}

func ngTest16(order binary.ByteOrder, value uint16) []byte {
	var b [2]byte
	order.PutUint16(b[:], value)
	return b[:]
}

func ngTestBlock(order binary.ByteOrder, kind uint32, body []byte) []byte {
	// #nosec G115 -- test blocks are small synthetic fixtures.
	size := uint32(len(body) + 12)
	out := append(ngTest32(order, kind), ngTest32(order, size)...)
	out = append(out, body...)
	return append(out, ngTest32(order, size)...)
}

func ngTestSection(order binary.ByteOrder, length uint64) []byte {
	body := append(ngTest32(order, 0x1a2b3c4d), ngTest16(order, 1)...)
	body = append(body, ngTest16(order, 0)...)
	var b [8]byte
	order.PutUint64(b[:], length)
	return ngTestBlock(order, 0x0a0d0d0a, append(body, b[:]...))
}

func ngTestInterface(order binary.ByteOrder, link uint16, snap uint32, resolution byte, offset int64) []byte {
	body := append(ngTest16(order, link), ngTest16(order, 0)...)
	body = append(body, ngTest32(order, snap)...)
	body = append(body, ngTest16(order, 9)...)
	body = append(body, ngTest16(order, 1)...)
	body = append(body, resolution, 0, 0, 0)
	body = append(body, ngTest16(order, 14)...)
	body = append(body, ngTest16(order, 8)...)
	var b [8]byte
	// #nosec G115 -- the fixture writes the signed offset's wire bits.
	order.PutUint64(b[:], uint64(offset))
	body = append(body, b[:]...)
	body = append(body, 0, 0, 0, 0)
	return ngTestBlock(order, 1, body)
}

func ngTestPacket(order binary.ByteOrder, kind, id uint32, ticks uint64, original uint32, raw []byte) []byte {
	var body []byte
	if kind == 3 {
		body = ngTest32(order, original)
	} else {
		if kind == 2 {
			// #nosec G115 -- legacy fixture interface IDs fit in 16 bits.
			body = append(ngTest16(order, uint16(id)), ngTest16(order, 17)...)
		} else {
			body = ngTest32(order, id)
		}
		// #nosec G115 -- the low word is intentionally truncated.
		body = append(body, ngTest32(order, uint32(ticks>>32))...)
		// #nosec G115 -- the low word is intentionally truncated.
		body = append(body, ngTest32(order, uint32(ticks))...)
		// #nosec G115 -- test payloads are small.
		body = append(body, ngTest32(order, uint32(len(raw)))...)
		body = append(body, ngTest32(order, original)...)
	}
	body = append(body, raw...)
	for len(body)%4 != 0 {
		body = append(body, 0)
	}
	return ngTestBlock(order, kind, body)
}

func TestPCAPNGSectionsInterfacesAndBytes(t *testing.T) {
	var input []byte
	input = append(input, ngTestSection(binary.LittleEndian, math.MaxUint64)...)
	input = append(input, ngTestInterface(binary.LittleEndian, 1, 3, 6, 0)...)
	input = append(input, ngTestInterface(binary.LittleEndian, 65000, 0, 0x80|10, -1)...)
	input = append(input, ngTestBlock(binary.LittleEndian, 0x12345678, []byte{1, 2, 3, 4})...)
	type expected struct {
		section, iface, link, kind uint32
		stamp                      *FrameTimestamp
		raw                        []byte
		offset                     uint64
	}
	var want []expected
	add := func(order binary.ByteOrder, section, iface, link, kind uint32, ticks uint64, original uint32, raw []byte, stamp *FrameTimestamp) {
		want = append(want, expected{section, iface, link, kind, stamp, raw, uint64(len(input))})
		input = append(input, ngTestPacket(order, kind, iface, ticks, original, raw)...)
	}
	add(binary.LittleEndian, 0, 0, 1, 3, 0, 5, []byte{0, 0xff, 1}, nil)
	add(binary.LittleEndian, 0, 1, 65000, 6, 2049, 2, []byte{9, 8}, &FrameTimestamp{Ticks: 2049, Base: 2, Exponent: 10, OffsetSeconds: -1})
	add(binary.LittleEndian, 0, 0, 1, 2, 1700000000123456, 2, []byte{7, 6}, &FrameTimestamp{Ticks: 1700000000123456, Base: 10, Exponent: 6})
	input = append(input, ngTestSection(binary.BigEndian, math.MaxUint64)...)
	input = append(input, ngTestInterface(binary.BigEndian, 101, 100, 9, 0)...)
	add(binary.BigEndian, 1, 0, 101, 6, 1700000000123456789, 1, []byte{5}, &FrameTimestamp{Ticks: 1700000000123456789, Base: 10, Exponent: 9})
	dir := t.TempDir()
	path, root := filepath.Join(dir, "input.pcapng"), filepath.Join(dir, "capture")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := Import(t.Context(), "pcapng", path, root)
	if err != nil || result.Packets != len(want) || result.ClockAdjustments != 0 {
		t.Fatalf("import: %+v, %v", result, err)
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
	if err != nil || len(events) != len(want)+1 || manifest.Options.Values["source_byte_order"] != "mixed" {
		t.Fatalf("capture: %d events, %+v, %v", len(events), manifest.Options.Values, err)
	}
	for i, w := range want {
		e := events[i+1]
		var m FrameMetadata
		if err := json.Unmarshal(e.Data, &m); err != nil {
			t.Fatal(err)
		}
		if m.Section == nil || *m.Section != w.section || m.InterfaceID == nil || *m.InterfaceID != w.iface ||
			m.LinkType != w.link || m.BlockType == nil || *m.BlockType != w.kind || m.SourceOffset != w.offset ||
			m.InterfaceImplicit != (w.kind == 3) || (m.Timestamp == nil) != (w.stamp == nil) ||
			(m.Timestamp != nil && *m.Timestamp != *w.stamp) || m.SourceSHA256 != result.SHA || e.Blob == nil {
			t.Fatalf("frame %d: %+v", i, m)
		}
		if w.kind == 2 && (m.DropsCount == nil || *m.DropsCount != 17) {
			t.Fatal("missing legacy drop count")
		}
		if w.kind == 3 && len(e.Annotations) == 0 {
			t.Fatal("missing absent timestamp annotation")
		}
		// #nosec G304 -- confined to the newly created test capture.
		blob, err := os.OpenInRoot(root, filepath.FromSlash(e.Blob.Path))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(blob)
		closeErr := blob.Close()
		if err != nil || closeErr != nil || !bytes.Equal(raw, w.raw) {
			t.Fatalf("frame %d bytes %x, %v, %v", i, raw, err, closeErr)
		}
		if !bytes.Equal(input[m.DataOffset:m.DataOffset+uint64(len(raw))], raw) {
			t.Fatal("incorrect source data offset")
		}
	}
}

func TestPCAPNGRejectsMalformedBlocks(t *testing.T) {
	order := binary.LittleEndian
	section := ngTestSection(order, math.MaxUint64)
	iface := ngTestInterface(order, 1, 4, 6, 0)
	packet := ngTestPacket(order, 6, 0, 1000000, 2, []byte{1, 2})
	valid := append(append(bytes.Clone(section), iface...), packet...)
	packetOffset := len(section) + len(iface)
	for name, mutate := range map[string]func([]byte) []byte{
		"missing section": func(b []byte) []byte { return b[len(section):] },
		"bad magic":       func(b []byte) []byte { b[8] = 0; return b },
		"version":         func(b []byte) []byte { b[12] = 2; return b },
		"short header":    func(b []byte) []byte { return b[:5] },
		"short block":     func(b []byte) []byte { return b[:len(b)-1] },
		"length mismatch": func(b []byte) []byte { b[len(b)-1] ^= 1; return b },
		"unaligned":       func(b []byte) []byte { b[4] = 27; return b },
		"oversized":       func(b []byte) []byte { order.PutUint32(b[4:8], maxPCAPNGBlock+4); return b },
		"section length":  func(b []byte) []byte { order.PutUint64(b[16:24], 4); return b },
		"interface":       func(b []byte) []byte { order.PutUint32(b[packetOffset+8:], 1); return b },
		"snapshot":        func(b []byte) []byte { order.PutUint32(b[packetOffset+20:], 5); return b },
		"packet size": func(b []byte) []byte {
			order.PutUint32(b[packetOffset+20:], 4)
			order.PutUint32(b[len(b)-4:], 0)
			return b
		},
		"option length":        func(b []byte) []byte { order.PutUint16(b[len(section)+18:], 65535); return b },
		"duplicate resolution": func(b []byte) []byte { order.PutUint16(b[len(section)+24:], 9); return b },
	} {
		t.Run(name, func(t *testing.T) {
			bad := mutate(bytes.Clone(valid))
			dir := t.TempDir()
			path, root := filepath.Join(dir, "bad"), filepath.Join(dir, "capture")
			if err := os.WriteFile(path, bad, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Import(t.Context(), "pcapng", path, root); err == nil {
				t.Fatal("malformed input accepted")
			}
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatalf("destination created on preflight failure: %v", err)
			}
		})
	}
}

func TestPCAPNGClockAndSectionBounds(t *testing.T) {
	for _, tc := range []struct {
		stamp FrameTimestamp
		want  time.Time
		bad   bool
	}{
		{FrameTimestamp{Ticks: 1, Base: 2, Exponent: 10, OffsetSeconds: -1}, time.Unix(0, -999023438).UTC(), false},
		{FrameTimestamp{Ticks: 1, Base: 10, Exponent: 127}, time.Unix(0, 0).UTC(), false},
		{FrameTimestamp{Ticks: math.MaxUint64, Base: 10, Exponent: 0}, time.Time{}, true},
		{FrameTimestamp{Base: 10, OffsetSeconds: math.MinInt64}, time.Time{}, true},
	} {
		got, err := ngTime(tc.stamp)
		if (err != nil) != tc.bad || (!tc.bad && !got.Equal(tc.want)) {
			t.Fatalf("%+v: %v, %v", tc.stamp, got, err)
		}
	}
	order := binary.LittleEndian
	iface := ngTestInterface(order, 1, 0, 6, 0)
	packet := ngTestPacket(order, 3, 0, 0, 1, []byte{7})
	input := append(ngTestSection(order, uint64(len(iface)+len(packet))), iface...)
	input = append(input, packet...)
	meta, err := scan(t.Context(), bytes.NewReader(input), "pcapng", nil)
	if err != nil || meta.count != 1 || !meta.start.Equal(time.Unix(0, 0)) {
		t.Fatalf("bounded untimed section: %+v, %v", meta, err)
	}
}
