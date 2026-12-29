package bedrock

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestWireViewUsesSameMeasuredPacket(t *testing.T) {
	m := capture.Manifest{Generator: capture.Generator{Name: "bedrock-engineering-suite"},
		Options: capture.CaptureOptions{Values: map[string]string{"protocol_id": strconv.Itoa(int(protocol.CurrentProtocol))}}}
	raw := []byte{2, 1, 0, 0x81, 0, 1, 0}
	event := capture.Event{Kind: "packet.raw", Direction: capture.DirectionServerToClient,
		Packet: &capture.PacketInfo{ID: packet.IDUpdateBlock},
		Blob:   &capture.BlobRef{Size: int64(len(raw)), Representation: "bedrock_packet_payload"}}
	fields, view := TraceFieldsWithView(m, event, raw)
	if fields.Issue != "" || view == nil {
		t.Fatalf("fields=%+v view=%+v", fields, view)
	}
	var decoded map[string]any
	if err := json.Unmarshal(view.Fields, &decoded); err != nil || decoded["NewBlockRuntimeID"] != float64(1) {
		t.Fatalf("decoded=%s error=%v", view.Fields, err)
	}
	found := false
	for _, span := range fields.Spans {
		if span.Path == "/NewBlockRuntimeID" && span.Offset == 3 && span.Length == 2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing measured span: %+v", fields)
	}
	for _, data := range [][]byte{raw[:3], append(append([]byte(nil), raw...), 0)} {
		event.Blob.Size = int64(len(data))
		fields, view = TraceFieldsWithView(m, event, data)
		if fields.Issue == "" || view != nil {
			t.Fatalf("failed decode exposed view: %+v %+v", fields, view)
		}
	}
	event.Blob.Size = int64(len(raw) + 1)
	if _, view := TraceFieldsWithView(m, event, raw); view != nil {
		t.Fatal("truncated preview exposed view")
	}
}
