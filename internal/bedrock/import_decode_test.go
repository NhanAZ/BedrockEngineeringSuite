package bedrock

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestDecodeImportedPacket(t *testing.T) {
	for _, tc := range []struct {
		id           uint32
		direction    capture.Direction
		body         []byte
		kind, status string
	}{
		{packet.IDSetTime, capture.DirectionServerToClient, []byte{0xf6, 1}, "packet.decoded", "decoded"},
		{packet.IDSetTime, capture.DirectionServerToClient, []byte{0x80}, "packet.decode_error", "partial"},
		{packet.IDSetTime, capture.DirectionServerToClient, []byte{0xf6, 1, 0}, "packet.decode_error", "partial"},
		{0x3ff, capture.DirectionServerToClient, []byte{1}, "packet.unknown", "unknown"},
		{packet.IDMobEquipment, capture.DirectionClientToServer, []byte{1, 2, 3}, "packet.decode_error", "partial"},
	} {
		e := DecodeImportedPacket(capture.Event{Direction: tc.direction, Packet: &capture.PacketInfo{ID: tc.id}}, tc.body)
		if e.Kind != tc.kind || e.Packet == nil || e.Packet.DecodeStatus != tc.status {
			t.Fatalf("id %d body %x: %+v", tc.id, tc.body, e)
		}
		if tc.kind == "packet.decode_error" && e.Error == nil {
			t.Fatal("partial decode lacks error")
		}
		if tc.id == packet.IDSetTime && tc.kind == "packet.decoded" {
			var data struct {
				Fields struct {
					Time int32 `json:"Time"`
				} `json:"fields"`
			}
			if err := json.Unmarshal(e.Data, &data); err != nil || data.Fields.Time != 123 {
				t.Fatalf("decoded fields %s, %v", e.Data, err)
			}
		}
	}
	item := DecodeImportedPacket(capture.Event{Direction: capture.DirectionClientToServer,
		Packet: &capture.PacketInfo{ID: packet.IDMobEquipment}}, []byte{1, 2, 3})
	if item.Error == nil || item.Error.Message != errItemContext.Error() {
		t.Fatalf("missing item context was not reported: %+v", item)
	}
	if e := DecodeImportedPacket(capture.Event{}, nil); e.Error == nil {
		t.Fatal("missing header accepted")
	}
}

func FuzzImportedPacketDecoder(f *testing.F) {
	f.Add(uint32(packet.IDSetTime), []byte{0xf6, 1})
	f.Add(uint32(packet.IDMobEquipment), []byte{1, 2, 3})
	f.Fuzz(func(t *testing.T, id uint32, body []byte) {
		if len(body) > 4096 {
			return
		}
		original := bytes.Clone(body)
		e := DecodeImportedPacket(capture.Event{Direction: capture.DirectionServerToClient, Packet: &capture.PacketInfo{ID: id}}, body)
		if !bytes.Equal(body, original) || e.Packet == nil {
			t.Fatal("decoder changed source bytes or lost packet identity")
		}
	})
}
