package bedrock

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

type benchmarkByteCount int64

func (n *benchmarkByteCount) Write(p []byte) (int, error) {
	*n += benchmarkByteCount(len(p))
	return len(p), nil
}

// BenchmarkWorldExport measures the paged capture-to-mcworld path. Fixture
// creation is outside the timed section and contains no captured user data.
func BenchmarkWorldExport(b *testing.B) {
	for _, columns := range []int{256, 4096} {
		b.Run(fmt.Sprintf("columns_%d", columns), func(b *testing.B) {
			var palette bytes.Buffer
			for _, name := range []string{"minecraft:air", "minecraft:stone"} {
				raw, err := nbt.MarshalEncoding(map[string]any{"name": name, "states": map[string]any{}, "version": int32(18168865)}, nbt.NetworkLittleEndian)
				if err != nil {
					b.Fatal(err)
				}
				palette.Write(raw)
			}
			paletteWorld := &World{}
			if err := paletteWorld.ReadBlockPalette(bytes.NewReader(palette.Bytes())); err != nil {
				b.Fatal(err)
			}
			var stoneID uint32
			for i, state := range paletteWorld.palette.states {
				if state.Name == "minecraft:stone" {
					stoneID = uint32(i) // The fixture has two palette entries.
				}
			}
			root := filepath.Join(b.TempDir(), "capture")
			rec, err := capture.New(root, capture.Options{
				GeneratorName: "bedrock-engineering-suite",
				Values:        map[string]string{"protocol_id": "2259"},
			})
			if err != nil {
				b.Fatal(err)
			}
			ctx := context.Background()
			_, err = rec.Record(ctx, capture.Record{Event: capture.Event{
				Kind: "packet.decoded", Direction: capture.DirectionServerToClient,
				SessionID: "synthetic", ConnectionID: "upstream-1", Channel: "upstream", Hop: 1,
				Packet: &capture.PacketInfo{ID: packet.IDStartGame, DecodeStatus: "decoded"},
				Data:   []byte(`{"fields":{"Dimension":0,"UseBlockNetworkIDHashes":false,"LevelID":"benchmark","Blocks":[]}}`),
			}})
			if err != nil {
				b.Fatal(err)
			}
			for i := range columns {
				for local := range 2 {
					p := &packet.UpdateBlock{
						Position:          protocol.BlockPos{int32(i%64*16 + local), 64, int32(i / 64 * 16)},
						NewBlockRuntimeID: stoneID,
					}
					var body bytes.Buffer
					p.Marshal(protocol.NewWriter(&body, 0))
					_, err = rec.Record(ctx, capture.Record{Event: capture.Event{
						Kind: "packet.raw", Direction: capture.DirectionServerToClient,
						SessionID: "synthetic", ConnectionID: "upstream-1", Channel: "upstream", Hop: 1,
						Packet: &capture.PacketInfo{ID: p.ID(), DecodeStatus: "decoded"},
					}, Raw: body.Bytes(), Representation: "bedrock_packet_payload"})
					if err != nil {
						b.Fatal(err)
					}
				}
			}
			if err := rec.Close("closed", nil); err != nil {
				b.Fatal(err)
			}
			manifest, err := capture.ReadManifest(root)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			var outputBytes benchmarkByteCount
			for range b.N {
				w, err := NewWorld(manifest)
				if err != nil {
					b.Fatal(err)
				}
				if err = w.ReadBlockPalette(bytes.NewReader(palette.Bytes())); err == nil {
					err = w.EnablePaging()
				}
				if err != nil {
					b.Fatal(err)
				}
				cursor, err := capture.OpenCursor(root)
				if err != nil {
					_ = w.Close()
					b.Fatal(err)
				}
				var addErr error
				_, _, err = cursor.Scan(ctx, 0, func(e capture.Event) bool {
					if IsWorldEvent(e) {
						addErr = w.Add(e, cursor)
					}
					return addErr == nil
				})
				if err == nil {
					err = addErr
				}
				if err == nil {
					err = w.FinishSource(cursor)
				}
				if err == nil {
					err = w.WriteMCWorld(&outputBytes, io.Discard)
				}
				closeCursor, closeWorld := cursor.Close(), w.Close()
				if err != nil || closeCursor != nil || closeWorld != nil {
					b.Fatalf("export: %v; cursor close: %v; world close: %v", err, closeCursor, closeWorld)
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(columns), "columns/op")
			b.ReportMetric(float64(1+2*columns), "events/op")
			b.ReportMetric(float64(outputBytes)/float64(b.N), "archive-B/op")
		})
	}
}
