package bedrock

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestWorldCaptureOverlayPrecedence(t *testing.T) {
	var palette bytes.Buffer
	for _, name := range []string{"minecraft:air", "minecraft:stone", "minecraft:dirt"} {
		palette.Write(worldTag(t, map[string]any{"name": name, "states": map[string]any{}, "version": int32(18168865)}))
	}
	paletteWorld := biomeTestWorld(t)
	if err := paletteWorld.ReadBlockPalette(bytes.NewReader(palette.Bytes())); err != nil {
		t.Fatal(err)
	}
	indices := map[string]uint32{}
	for i, state := range paletteWorld.palette.states {
		indices[state.Name] = uint32(i) // The fixture has three palette entries.
	}
	stone, dirt := indices["minecraft:stone"], indices["minecraft:dirt"]
	type fixture struct {
		id             string
		root           string
		chunk, block   uint32
		entity, marker string
	}
	var fixtures []fixture
	for i, f := range []fixture{
		{id: "first", chunk: stone, block: dirt, entity: "minecraft:pig", marker: "first"},
		{id: "second", chunk: dirt, block: stone, entity: "minecraft:cow", marker: "second"},
	} {
		f.root = filepath.Join(t.TempDir(), "capture")
		rec, err := capture.New(f.root, capture.Options{
			CaptureID: f.id, GeneratorName: "bedrock-engineering-suite",
			Values: map[string]string{"protocol_id": "2259"},
		})
		if err != nil {
			t.Fatal(err)
		}
		record := func(record capture.Record) {
			t.Helper()
			record.Event.SessionID, record.Event.ConnectionID = f.id, "upstream-1"
			record.Event.Channel, record.Event.Hop = "upstream", 1
			record.Event.Direction = capture.DirectionServerToClient
			if _, err := rec.Record(context.Background(), record); err != nil {
				t.Fatal(err)
			}
		}
		record(capture.Record{Event: capture.Event{Kind: "packet.decoded",
			Packet: &capture.PacketInfo{ID: packet.IDStartGame, DecodeStatus: "decoded"},
			Data:   []byte(`{"fields":{"Dimension":0,"UseBlockNetworkIDHashes":false,"LevelID":"overlay","Blocks":[]}}`)}})
		if f.chunk > 2 {
			t.Fatal("fixture palette index exceeds two")
		}
		chunkBody := []byte{9, 1, 0, 1, byte(f.chunk * 2)} //nolint:gosec // The fixture checks the three-entry palette bound above.
		for _, p := range []packet.Packet{
			&packet.LevelChunk{Position: protocol.ChunkPos{0, 0}, SubChunkCount: 1,
				RawPayload: chunkBody},
			&packet.UpdateBlock{Position: protocol.BlockPos{1, 1, 1}, NewBlockRuntimeID: f.block},
			&packet.AddActor{EntityUniqueID: 17, EntityRuntimeID: uint64(i + 1), EntityType: f.entity},
			&packet.BlockActorData{Position: protocol.BlockPos{1, 1, 1}, NBTData: map[string]any{
				"id": "Chest", "x": int32(1), "y": int32(1), "z": int32(1), "Marker": f.marker,
			}},
		} {
			var raw bytes.Buffer
			p.Marshal(protocol.NewWriter(&raw, 0))
			record(capture.Record{Event: capture.Event{Kind: "packet.raw",
				Packet: &capture.PacketInfo{ID: p.ID(), DecodeStatus: "decoded"}},
				Raw: raw.Bytes(), Representation: "bedrock_packet_payload"})
		}
		if err := rec.Close("closed", nil); err != nil {
			t.Fatal(err)
		}
		fixtures = append(fixtures, f)
	}
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		t.Run(fmt.Sprintf("%d_then_%d", order[0], order[1]), func(t *testing.T) {
			first, last := fixtures[order[0]], fixtures[order[1]]
			m, err := capture.ReadManifest(first.root)
			if err != nil {
				t.Fatal(err)
			}
			w, err := NewWorld(m)
			if err != nil {
				t.Fatal(err)
			}
			if err = w.ReadBlockPalette(bytes.NewReader(palette.Bytes())); err != nil {
				t.Fatal(err)
			}
			if err = w.EnablePaging(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := w.Close(); err != nil {
					t.Error(err)
				}
			}()
			for i, source := range []fixture{first, last} {
				cursor, err := capture.OpenCursor(source.root)
				if err != nil {
					t.Fatal(err)
				}
				if i > 0 {
					m, err := cursor.Manifest()
					if err != nil {
						t.Fatal(err)
					}
					if err := w.NextSource(m); err != nil {
						t.Fatal(err)
					}
				}
				var addErr error
				_, _, scanErr := cursor.Scan(context.Background(), 0, func(e capture.Event) bool {
					if IsWorldEvent(e) {
						addErr = w.Add(e, cursor)
					}
					return addErr == nil
				})
				if scanErr != nil || addErr != nil {
					t.Fatal(scanErr, addErr)
				}
				if err := w.FinishSource(cursor); err != nil {
					t.Fatal(err)
				}
				if err := cursor.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if len(w.sources) != 2 || w.sources[0].Capture != first.id || w.sources[1].Capture != last.id || w.sources[1].Overlaid != 1 {
				t.Fatalf("source order or overlap lost: %+v", w.sources)
			}
			s := w.order[0]
			w.pages.load(s)
			if w.pages.err != nil {
				t.Fatal(w.pages.err)
			}
			layer := s.Layers[0]
			if layer == nil || layer.ids[0] != last.chunk || layer.ids[cellIndex(protocol.BlockPos{1, 1, 1})] != last.block || s.lastSource != 1 {
				t.Fatal("later chunk and block update did not win")
			}
			actor := s.actors[cellIndex(protocol.BlockPos{1, 1, 1})]
			if !bytes.Contains(actor.NBT, []byte(`"Marker":"`+last.marker+`"`)) || actor.Sequence != 5 {
				t.Fatalf("block entity overlay = %+v", actor)
			}
			entities := w.visibleEntities()
			if len(entities) != 1 || entities[0].Type != last.entity || entities[0].source != 1 {
				t.Fatalf("entity overlay = %+v", entities)
			}
			var archive bytes.Buffer
			if err := w.WriteMCWorld(&archive, io.Discard); err != nil {
				t.Fatal(err)
			}
			reader, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
			if err != nil {
				t.Fatal(err)
			}
			var report saveReport
			for _, file := range reader.File {
				if file.Name == "bedrock-engineering-suite.json" {
					body, err := file.Open()
					if err != nil {
						t.Fatal(err)
					}
					err = json.NewDecoder(body).Decode(&report)
					_ = body.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if len(report.Sources) != 2 || report.Sources[0].Capture != first.id || report.Sources[1].Capture != last.id {
				t.Fatalf("archive source provenance = %+v", report.Sources)
			}
			if report.Actors != 1 || report.Entities != 1 || report.Columns != 1 {
				t.Fatalf("archive overlay counts = %+v", report)
			}
		})
	}
}
