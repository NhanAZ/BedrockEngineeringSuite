package bedrock

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func TestWorldUnresolvedCustomStates(t *testing.T) {
	for _, tc := range []struct {
		name, declaration string
	}{
		{"missing name", `[{"Name":"demo:missing","Properties":{}}]`},
		{"missing permutation", `[{"Name":"demo:lamp","Properties":{"properties":[{"name":"demo:power","enum":[0,1]}]}}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, hashed := range []bool{false, true} {
				w := biomeTestWorld(t)
				var palette bytes.Buffer
				for _, state := range []map[string]any{
					{"name": "minecraft:air", "states": map[string]any{}, "version": int32(18168865)},
					{"name": "demo:lamp", "states": map[string]any{"demo:power": int32(0)}, "version": int32(18168865)},
				} {
					palette.Write(worldTag(t, state))
				}
				if err := w.ReadBlockPalette(&palette); err != nil {
					t.Fatal(err)
				}
				in := worldInput{sequence: 7, mode: blockMode{hashes: &hashed}}
				if err := w.bindRegistry(&in, json.RawMessage(tc.declaration)); err == nil {
					t.Fatal("accepted incomplete custom registry")
				}
				w.modes[in.flow] = in.mode
				if len(in.blocks) != 1 || w.registryRow(in, in.blocks[0])["registered"] != false {
					t.Fatal("unresolved declaration was not preserved")
				}
				var registry bytes.Buffer
				if err := json.NewEncoder(&registry).Encode(w.registryRow(in, in.blocks[0])); err != nil ||
					!strings.Contains(registry.String(), in.blocks[0].Name) ||
					!strings.Contains(registry.String(), `"registered":false`) {
					t.Fatal(registry.String(), err)
				}
				var id uint32
				if hashed {
					var err error
					id, err = w.palette.custom["demo:lamp"][0].networkHash()
					if err != nil {
						t.Fatal(err)
					}
				}
				// Indexed IDs cannot be trusted without a bound registry.
				if w.resolve(in.flow, id) != nil {
					t.Fatal("unbound custom state resolved")
				}
				if err := w.patch(worldInput{sequence: 8}, 0, protocol.BlockPos{1, 1, 1}, 0, id); err != nil {
					t.Fatal(err)
				}
				var states bytes.Buffer
				if err := w.writePalette(json.NewEncoder(&states)); err != nil ||
					!strings.Contains(states.String(), `"state":null`) {
					t.Fatal(states.String(), err)
				}
				var archive bytes.Buffer
				if err := w.WriteMCWorld(&archive, io.Discard); err == nil || archive.Len() != 0 {
					t.Fatal("wrote an unresolved custom registry", err)
				}
			}
		})
	}
}

func TestWorldUnknownIDWithBoundCustomRegistry(t *testing.T) {
	w := biomeTestWorld(t)
	var palette bytes.Buffer
	for _, state := range []map[string]any{
		{"name": "minecraft:air", "states": map[string]any{}, "version": int32(18168865)},
		{"name": "demo:lamp", "states": map[string]any{"demo:power": int32(0)}, "version": int32(18168865)},
	} {
		palette.Write(worldTag(t, state))
	}
	if err := w.ReadBlockPalette(&palette); err != nil {
		t.Fatal(err)
	}
	hashed := true
	in := worldInput{mode: blockMode{hashes: &hashed}}
	if err := w.bindRegistry(&in, json.RawMessage(`[{"Name":"demo:lamp","Properties":{"properties":[{"name":"demo:power","enum":[0]}]}}]`)); err != nil {
		t.Fatal(err)
	}
	w.modes[in.flow] = in.mode
	const unknown uint32 = 0xffffffff
	if w.resolve(in.flow, unknown) != nil {
		t.Fatal("unknown ID resolved")
	}
	if err := w.patch(worldInput{sequence: 9}, 0, protocol.BlockPos{1, 1, 1}, 0, unknown); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := w.WriteMCWorld(&archive, io.Discard); err == nil ||
		!strings.Contains(err.Error(), "unresolved or unsupported runtime ID") || archive.Len() != 0 {
		t.Fatal("unknown ID was not rejected before archive output", err)
	}
}
