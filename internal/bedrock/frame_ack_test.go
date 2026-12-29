package bedrock

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func frameFixture(mode byte, datagram, index, sequence uint32, payload byte) []byte {
	u24 := func(dst []byte, n uint32) []byte {
		return append(dst, byte(n&0xff), byte(n>>8&0xff), byte(n>>16&0xff))
	}
	b := u24([]byte{0x84}, datagram)
	b = append(b, mode<<5|0x10, 0, 8)
	if mode >= 2 {
		b = u24(b, datagram)
	}
	if mode == 1 || mode == 4 {
		b = u24(b, sequence)
	}
	if mode == 1 || mode == 3 || mode == 4 {
		b = append(u24(b, 7), 1)
	}
	b = binary.BigEndian.AppendUint32(b, 2)
	b = binary.BigEndian.AppendUint16(b, 9)
	b = binary.BigEndian.AppendUint32(b, index)
	return append(b, payload)
}

func TestReliableSplitClassesAndAcknowledgementLinks(t *testing.T) {
	a := &capture.Endpoint{Network: "udp", Address: "a:1"}
	b := &capture.Endpoint{Network: "udp", Address: "b:2"}
	for _, mode := range []byte{2, 3, 4} {
		t.Run(string(rune('0'+mode)), func(t *testing.T) {
			var report FrameReport
			e := capture.Event{SessionID: "s", ConnectionID: "c", Channel: "upstream", Stage: "dial",
				Direction: capture.DirectionClientToServer, Source: a, Destination: b}
			add := func(seq uint64, raw []byte) {
				t.Helper()
				e.Sequence = seq
				if err := report.observe(e, raw); err != nil {
					t.Fatal(err)
				}
			}
			add(1, frameFixture(mode, 10, 1, 5, 'B'))
			add(2, frameFixture(mode, 11, 0, 5, 'A'))
			e.Direction, e.Source, e.Destination = capture.DirectionServerToClient, b, a
			// Inclusive range 10..11, followed by a NACK for 10.
			add(3, []byte{0xc0, 0, 1, 0, 10, 0, 0, 11, 0, 0})
			add(4, []byte{0xa0, 0, 1, 1, 10, 0, 0})
			var out bytes.Buffer
			if err := report.Write(&out, "test"); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{`"payload_base64":"QUI="`, `"relations":3`, `"class":"ack","ack_sequence":3,"datagram_sequence":10,"source_sequence":1`, `"class":"nack","ack_sequence":4`} {
				if !strings.Contains(out.String(), want) {
					t.Fatalf("missing %s: %s", want, out.String())
				}
			}
			var again bytes.Buffer
			if err := report.Write(&again, "test"); err != nil || !bytes.Equal(out.Bytes(), again.Bytes()) {
				t.Fatal("finalized report changed", err)
			}
		})
	}
}

func TestAcknowledgementAmbiguityAndScope(t *testing.T) {
	a := &capture.Endpoint{Address: "a"}
	b := &capture.Endpoint{Address: "b"}
	e := capture.Event{SessionID: "s", ConnectionID: "c", Direction: capture.DirectionClientToServer, Source: a, Destination: b}
	var report FrameReport
	for _, seq := range []uint64{1, 2} {
		e.Sequence = seq
		if err := report.observe(e, frameFixture(2, 10, 0, 0, 'A')); err != nil {
			t.Fatal(err)
		}
	}
	e.Sequence, e.Direction, e.Source, e.Destination = 3, capture.DirectionServerToClient, b, a
	if err := report.observe(e, []byte{0xc0, 0, 1, 1, 10, 0, 0}); err != nil {
		t.Fatal(err)
	}
	e.Sequence, e.ConnectionID = 4, "other"
	if err := report.observe(e, []byte{0xa0, 0, 1, 1, 10, 0, 0}); err != nil {
		t.Fatal(err)
	}
	e.Sequence, e.ConnectionID = 5, ""
	if err := report.observe(e, []byte{0xc0, 0, 1, 1, 10, 0, 0}); err != nil {
		t.Fatal(err)
	}
	e.Sequence = 6
	if err := report.observe(e, []byte{0xc0, 0, 2, 1, 10, 0, 0, 1, 10, 0, 0}); err != nil {
		t.Fatal(err)
	}
	e.Sequence = 7
	if err := report.observe(e, []byte{0xc0, 0, 1, 0, 0, 0, 0, 255, 255, 255}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := report.Write(&out, "test"); err != nil {
		t.Fatal(err)
	}
	if len(report.relations) != 0 {
		t.Fatal("ambiguous or unrelated acknowledgement linked", out.String())
	}
	for _, want := range []string{"ambiguous", "unobserved", "lacks connection", "overlapping", "exceeds 8192"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s: %s", want, out.String())
		}
	}
}
