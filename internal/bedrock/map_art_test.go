package bedrock

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func TestMapArtFramesAndGaps(t *testing.T) {
	for facing := int32(0); facing < 6; facing++ {
		t.Run(strconv.Itoa(int(facing)), func(t *testing.T) {
			w := biomeTestWorld(t)
			var palette bytes.Buffer
			for _, state := range []map[string]any{
				{"name": "minecraft:air", "states": map[string]any{}, "version": int32(18168865)},
				{"name": "minecraft:frame", "states": map[string]any{"facing_direction": facing}, "version": int32(18168865)},
			} {
				palette.Write(worldTag(t, state))
			}
			if err := w.ReadBlockPalette(&palette); err != nil {
				t.Fatal(err)
			}
			hashed := true
			w.modes[worldFlow{}] = blockMode{hashes: &hashed}
			var id uint32
			for _, state := range w.palette.states {
				if state.Name == "minecraft:frame" {
					var err error
					id, err = state.networkHash()
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			m, err := NewMapTextures(w.manifest)
			if err != nil {
				t.Fatal(err)
			}
			tile := &mapTile{mapIdentity: mapIdentity{MapID: 42}, pixels: image.NewNRGBA(image.Rect(0, 0, 128, 128)), known: image.NewGray(image.Rect(0, 0, 128, 128))}
			tile.pixels.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
			tile.known.SetGray(0, 0, color.Gray{Y: 255})
			m.Tiles = append(m.Tiles, tile)
			m.byKey[tile.mapIdentity] = tile
			position := func(u, v int32) [3]int32 {
				switch facing {
				case 0:
					return [3]int32{-u, 0, v}
				case 1:
					return [3]int32{u, 0, v}
				case 2:
					return [3]int32{-u, -v, 0}
				case 3:
					return [3]int32{u, -v, 0}
				case 4:
					return [3]int32{0, -v, u}
				default:
					return [3]int32{0, -v, -u}
				}
			}
			add := func(u, v int32, rotation float32, mapID int64) {
				t.Helper()
				pos := position(u, v)
				in := worldInput{sequence: 1}
				if err := w.patch(in, 0, protocol.BlockPos(pos), 0, id); err != nil {
					t.Fatal(err)
				}
				raw := worldTag(t, map[string]any{"id": "ItemFrame", "x": pos[0], "y": pos[1], "z": pos[2],
					"ItemRotation": rotation, "Item": map[string]any{"Name": "minecraft:filled_map", "tag": map[string]any{"map_uuid": mapID}}})
				if err := w.readActor(bytes.NewReader(raw), in, 0, nil, nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			for v := int32(0); v < 3; v++ {
				for u := int32(0); u < 3; u++ {
					if u == 1 && v == 1 {
						continue
					}
					rotation := float32(0)
					if u == 0 && v == 0 {
						rotation = 90
					}
					add(u, v, rotation, 42)
				}
			}
			add(8, 0, 0, 42)
			add(4, 0, 45, 42)
			add(5, 0, 0, 99)
			report, err := w.StitchMapArt(context.Background(), m)
			if err != nil || len(report.Groups) != 2 || len(report.Groups[0].Frames) != 8 || len(report.Unplaced) != 2 {
				t.Fatal(report, err)
			}
			img, err := png.Decode(bytes.NewReader(report.Groups[0].PNG))
			if err != nil || img.Bounds().Dx() != 384 || img.Bounds().Dy() != 384 {
				t.Fatal("invalid group image", err)
			}
			r, _, _, alpha := img.At(127, 0).RGBA()
			_, _, _, gap := img.At(128, 128).RGBA()
			if r != 65535 || alpha != 65535 || gap != 0 {
				t.Fatal("rotation or gap lost")
			}
			for _, state := range w.palette.states {
				if state.Name == "minecraft:frame" {
					delete(state.States, "facing_direction")
				}
			}
			found := false
			for _, section := range w.order {
				for index, actor := range section.actors {
					if actor.Position == position(0, 0) {
						found = true
						frame, tile, _ := w.artFrame(section, index, actor, m)
						if tile != nil || frame.Reason != "missing frame facing" {
							t.Fatal("unknown facing was placed", frame)
						}
					}
				}
			}
			if !found {
				t.Fatal("frame fixture missing")
			}
		})
	}
}
