package main

import (
	"bytes"
	"encoding/json"
	"hash/fnv"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestInspectMapArt(t *testing.T) {
	root := filepath.Join(t.TempDir(), "capture")
	rec, err := capture.New(root, capture.Options{CaptureID: "art", GeneratorName: "bedrock-engineering-suite", Values: map[string]string{"protocol_id": "2259"}})
	if err != nil {
		t.Fatal(err)
	}
	event := capture.Event{Kind: "packet.decoded", SessionID: "art", ConnectionID: "c", Channel: "upstream", Direction: capture.DirectionServerToClient,
		Packet: &capture.PacketInfo{ID: packet.IDStartGame}, Data: json.RawMessage(`{"fields":{"Dimension":0,"UseBlockNetworkIDHashes":false,"Blocks":[]}}`)}
	if _, err := rec.Record(t.Context(), capture.Record{Event: event}); err != nil {
		t.Fatal(err)
	}
	add := func(p packet.Packet) {
		t.Helper()
		var body bytes.Buffer
		p.Marshal(protocol.NewWriter(&body, 0))
		event.Kind, event.Data, event.Packet = "packet.raw", nil, &capture.PacketInfo{ID: p.ID()}
		if _, err := rec.Record(t.Context(), capture.Record{Event: event, Raw: body.Bytes(), Representation: "bedrock_packet_payload"}); err != nil {
			t.Fatal(err)
		}
	}
	hash := func(name string) uint64 {
		h := fnv.New64()
		_, _ = h.Write([]byte(name))
		return h.Sum64()
	}
	var frameID uint32
	if hash("minecraft:frame") > hash("minecraft:air") {
		frameID = 1
	}
	add(&packet.UpdateBlock{Position: protocol.BlockPos{0, 0, 0}, NewBlockRuntimeID: frameID})
	add(&packet.BlockActorData{Position: protocol.BlockPos{0, 0, 0}, NBTData: map[string]any{
		"id": "ItemFrame", "x": int32(0), "y": int32(0), "z": int32(0), "ItemRotation": float32(0),
		"Item": map[string]any{"Name": "minecraft:filled_map", "tag": map[string]any{"map_uuid": int64(42)}},
	}})
	add(&packet.ClientBoundMapItemData{MapID: 42, Width: protocol.Option(int32(1)), Height: protocol.Option(int32(1)),
		XOffset: protocol.Option(int32(0)), YOffset: protocol.Option(int32(0)), Pixels: protocol.Option([]color.RGBA{{R: 255, A: 255}})})
	if err := rec.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	var palette bytes.Buffer
	for _, state := range []map[string]any{
		{"name": "minecraft:air", "states": map[string]any{}, "version": int32(18168865)},
		{"name": "minecraft:frame", "states": map[string]any{"facing_direction": int32(3)}, "version": int32(18168865)},
	} {
		if err := nbt.NewEncoder(&palette).Encode(state); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "palette.nbt")
	if err := os.WriteFile(path, palette.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	out := inspectOutput(t, root, 0, "--format", "map-art", "--block-palette", path)
	var report struct {
		Groups []struct {
			Frames []json.RawMessage `json:"frames"`
		} `json:"groups"`
		Unplaced []json.RawMessage `json:"unplaced_frames"`
	}
	if err := json.Unmarshal(out, &report); err != nil || len(report.Groups) != 1 || len(report.Groups[0].Frames) != 1 || len(report.Unplaced) != 0 {
		t.Fatal(string(out), err)
	}
	inspectOutput(t, root, 2, "--format", "map-art")
}
