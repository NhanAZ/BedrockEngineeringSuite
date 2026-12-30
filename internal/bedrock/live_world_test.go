package bedrock

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestLiveWorldUsesOnlyRecordedTerrain(t *testing.T) {
	root := filepath.Join(t.TempDir(), "capture")
	r, err := capture.New(root, capture.Options{Values: map[string]string{"protocol_id": "2259"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	start := capture.Event{Kind: "packet.decoded", Direction: capture.DirectionServerToClient,
		Channel: "bridge", Packet: &capture.PacketInfo{ID: packet.IDStartGame, DecodeStatus: "decoded"},
		Data: []byte(`{"fields":{"Dimension":0,"UseBlockNetworkIDHashes":false,"Blocks":[]}}`)}
	if _, err := r.Record(ctx, capture.Record{Event: start}); err != nil {
		t.Fatal(err)
	}
	for i, flow := range []string{"one", "two", "one"} {
		p := &packet.UpdateBlock{Position: protocol.BlockPos{int32(i), 2, 1}, NewBlockRuntimeID: 7}
		in := composedInput(t, uint64(i+2), p)
		event := capture.Event{Kind: "packet.raw", Direction: capture.DirectionServerToClient,
			Channel: "upstream", ConnectionID: flow, Packet: &capture.PacketInfo{ID: p.ID()}}
		// The initial StartGame belongs to the same flow as the updates.
		event.ConnectionID = ""
		if flow == "two" {
			event.ConnectionID = "other"
		}
		if _, err := r.Record(ctx, capture.Record{Event: event, Raw: in.raw, Representation: "bedrock_packet_payload"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	cursor, err := capture.OpenCursor(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cursor.Close() }()
	manifest, err := cursor.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	live, err := NewLiveWorld(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var addErr error
	_, _, err = cursor.Scan(ctx, 0, func(e capture.Event) bool {
		addErr = live.Add(e, cursor)
		return addErr == nil
	})
	if err != nil || addErr != nil {
		t.Fatal(err, addErr)
	}
	origin := [2]int32{0, 0}
	view, err := live.Map(ctx, 0, &origin)
	if err != nil || view.UnresolvedPixels != 2 || view.UnknownPixels != 128*128-2 ||
		view.SkippedFlows != 1 || view.Applied != 3 || view.Issues != 0 {
		t.Fatalf("view %+v, error %v", view, err)
	}
	imageBytes, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(view.Image, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(bytes.NewReader(imageBytes))
	if err != nil || image.Bounds().Dx() != 128 || image.Bounds().Dy() != 128 {
		t.Fatal("invalid map image", err)
	}
	far := [2]int32{100, 100}
	view, err = live.Map(ctx, 0, &far)
	if err != nil || view.OutsideSections != 1 || view.UnknownPixels != 128*128 {
		t.Fatalf("outside view %+v, %v", view, err)
	}
	edge := [2]int32{math.MinInt32, math.MaxInt32}
	view, err = live.Map(ctx, 1000, &edge)
	if err != nil || view.MinChunk[0] != math.MinInt32 || view.MinChunk[1] != math.MaxInt32-7 || view.UnknownPixels != 128*128 {
		t.Fatalf("edge view %+v, %v", view, err)
	}
	if result, err := capture.Verify(root); err != nil || len(result.Issues) != 0 {
		t.Fatal("capture changed", result.Issues, err)
	}
}
