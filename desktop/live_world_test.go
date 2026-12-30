package main

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestWorldMapFollowsCaptureWithoutChangingIt(t *testing.T) {
	root := filepath.Join(t.TempDir(), "capture")
	r, err := capture.New(root, capture.Options{Values: map[string]string{"protocol_id": "2259"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close("closed", nil) }()
	ctx := context.Background()
	_, err = r.Record(ctx, capture.Record{Event: capture.Event{
		Kind: "packet.decoded", Channel: "bridge", Direction: capture.DirectionServerToClient,
		Packet: &capture.PacketInfo{ID: packet.IDStartGame, DecodeStatus: "decoded"},
		Data:   []byte(`{"fields":{"Dimension":0,"UseBlockNetworkIDHashes":false,"Blocks":[]}}`),
	}})
	if err != nil {
		t.Fatal(err)
	}
	writeBlock := func(x int32) {
		t.Helper()
		p := &packet.UpdateBlock{Position: protocol.BlockPos{x, 1, 0}, NewBlockRuntimeID: 5}
		var raw bytes.Buffer
		p.Marshal(protocol.NewWriter(&raw, 0))
		_, err := r.RecordReader(ctx, capture.Event{Kind: "packet.raw", Channel: "upstream",
			Direction: capture.DirectionServerToClient, Packet: &capture.PacketInfo{ID: p.ID()}},
			&raw, int64(raw.Len()), "application/octet-stream", "bedrock_packet_payload")
		if err != nil {
			t.Fatal(err)
		}
	}
	d := &Desktop{}
	defer d.CloseWorldMap()
	writeBlock(0)
	first, err := d.WorldMap(root, 0, true, 0, 0)
	if err != nil || first.Sequence != 2 || first.World.UnresolvedPixels != 1 || first.Status != "open" {
		t.Fatalf("first map %+v, %v", first, err)
	}
	writeBlock(1)
	second, err := d.WorldMap(root, 0, false, 0, 0)
	if err != nil || second.Sequence != 3 || second.World.UnresolvedPixels != 2 {
		t.Fatalf("second map %+v, %v", second, err)
	}
	if err := r.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	closed, err := d.WorldMap(root, 0, false, 0, 0)
	if err != nil || closed.Status != "closed" || closed.Sequence != 3 {
		t.Fatalf("closed map %+v, %v", closed, err)
	}
	d.CloseWorldMap()
	if result, err := capture.Verify(root); err != nil || len(result.Issues) != 0 {
		t.Fatalf("capture verification %+v, %v", result.Issues, err)
	}
}
