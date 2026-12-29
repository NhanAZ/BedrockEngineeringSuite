package bedrock

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/captureimport"
)

func importedTestEvent(t testing.TB, link uint32, raw []byte) capture.Event {
	t.Helper()
	data, err := json.Marshal(struct {
		Schema string `json:"schema"`
		captureimport.FrameMetadata
	}{captureimport.FrameSchema, captureimport.FrameMetadata{
		SourceSHA256: "test-source", Record: 3, SourceOffset: 24, DataOffset: 40, LinkType: link,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return capture.Event{Sequence: 4, Kind: "import.frame", Data: data,
		Blob: &capture.BlobRef{Size: int64(len(raw)), Representation: "link_layer_frame"}}
}

func testIPv4UDP(payload []byte) []byte {
	raw := make([]byte, 28, 28+len(payload))
	raw[0], raw[8], raw[9] = 0x45, 64, 17
	// #nosec G115 -- test payloads are small.
	binary.BigEndian.PutUint16(raw[2:4], uint16(28+len(payload)))
	copy(raw[12:16], []byte{192, 0, 2, 1})
	copy(raw[16:20], []byte{198, 51, 100, 2})
	binary.BigEndian.PutUint16(raw[20:22], 19132)
	binary.BigEndian.PutUint16(raw[22:24], 19133)
	// #nosec G115 -- test payloads are small.
	binary.BigEndian.PutUint16(raw[24:26], uint16(8+len(payload)))
	return append(raw, payload...)
}

func TestImportedFrameNetworkAndRakNet(t *testing.T) {
	payload := []byte{0x84, 1, 0, 0, 0, 0, 8, 'A'}
	ip := testIPv4UDP(payload)
	ether := append(make([]byte, 12), 0x81, 0, 0, 1, 8, 0)
	ether = append(ether, ip...)
	for _, tc := range []struct {
		link      uint32
		raw       []byte
		udpOffset int
	}{
		{1, ether, 38},
		{101, ip, 20},
		{228, ip, 20},
		{113, append(append(make([]byte, 14), 8, 0), ip...), 36},
		{276, append(append([]byte{8, 0}, make([]byte, 18)...), ip...), 40},
	} {
		f := TraceFields(capture.Manifest{}, importedTestEvent(t, tc.link, tc.raw), tc.raw)
		if f.Issue != "" || f.Frame == nil || f.Frame.Record != 3 || f.Network == nil ||
			f.Network.Source != "192.0.2.1" || f.Network.Target != "198.51.100.2" ||
			f.Network.UDP == nil || f.Network.UDP.Offset != tc.udpOffset || f.Network.UDP.SourcePort != 19132 ||
			f.Packet != "RakNet candidate" {
			t.Fatalf("link %d: %+v", tc.link, f)
		}
		found := false
		for _, span := range f.Spans {
			if span.Offset < 0 || span.Length < 1 || span.Offset+span.Length > len(tc.raw) {
				t.Fatalf("invalid span: %+v", span)
			}
			if span.Path == "/RakNet/Frames/0/Payload" {
				found = span.Offset == tc.udpOffset+8+7 && bytes.Equal(tc.raw[span.Offset:span.Offset+span.Length], []byte{'A'})
			}
		}
		if !found {
			t.Fatalf("missing payload span: %+v", f.Spans)
		}
	}
}

func TestImportedFrameIPv6AndFailures(t *testing.T) {
	udp := testIPv4UDP([]byte{0xc0, 0, 1, 1, 1, 0, 0})[20:]
	v6 := make([]byte, 48+len(udp))
	v6[0], v6[6], v6[40] = 0x60, 0, 17 // hop-by-hop, then UDP
	copy(v6[8:24], []byte{0x20, 1, 0xd, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1})
	copy(v6[24:40], []byte{0x20, 1, 0xd, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2})
	// #nosec G115 -- synthetic UDP payload is small.
	binary.BigEndian.PutUint16(v6[4:6], uint16(8+len(udp)))
	copy(v6[48:], udp)
	f := TraceFields(capture.Manifest{}, importedTestEvent(t, 229, v6), v6)
	if f.Issue != "" || f.Network == nil || f.Network.Protocol != 17 || f.Network.Source != "2001:db8::1" ||
		f.Network.UDP == nil || f.Network.UDP.Offset != 48 || f.Packet != "RakNet candidate" {
		t.Fatalf("IPv6: %+v", f)
	}
	fragment := bytes.Clone(v6)
	fragment[6], fragment[40], fragment[43] = 44, 17, 1
	v4frag := testIPv4UDP([]byte{0x84})
	v4frag[6] = 0x20
	badUDP := testIPv4UDP([]byte{0x84})
	badUDP[24], badUDP[25] = 0, 7
	for _, tc := range []struct {
		link uint32
		raw  []byte
	}{
		{65000, []byte{1, 2}}, {1, []byte{1}}, {101, v4frag}, {229, fragment},
		{228, badUDP}, {229, v6[:45]}, {228, testIPv4UDP([]byte("ordinary UDP"))},
		{229, testIPv4UDP([]byte{1})}, {228, testIPv4UDP([]byte{0x84})},
	} {
		f := TraceFields(capture.Manifest{}, importedTestEvent(t, tc.link, tc.raw), tc.raw)
		if f.Issue == "" {
			t.Fatalf("expected diagnostic for link %d: %+v", tc.link, f)
		}
	}
	if !rakNetCandidate(append([]byte{5}, []byte{0, 0xff, 0xff, 0, 0xfe, 0xfe, 0xfe, 0xfe, 0xfd, 0xfd, 0xfd, 0xfd, 0x12, 0x34, 0x56, 0x78}...)) ||
		rakNetCandidate([]byte{1, 2, 3}) {
		t.Fatal("offline magic recognition")
	}
}

func FuzzImportedFrameTrace(f *testing.F) {
	f.Add(uint32(1), []byte{0, 1, 2})
	f.Add(uint32(101), testIPv4UDP([]byte{0x84, 1, 0, 0, 0, 0, 8, 1}))
	f.Fuzz(func(t *testing.T, link uint32, raw []byte) {
		if len(raw) > MaxTraceBytes {
			return
		}
		f := TraceFields(capture.Manifest{}, importedTestEvent(t, link, raw), raw)
		for _, span := range f.Spans {
			if span.Offset < 0 || span.Length < 1 || span.Offset+span.Length > len(raw) {
				t.Fatalf("invalid span: %+v", span)
			}
		}
	})
}
