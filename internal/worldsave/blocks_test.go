package worldsave

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func diskState(t *testing.T, name string, version int32) []byte {
	t.Helper()
	b, err := nbt.MarshalEncoding(struct {
		Name    string         `nbt:"name"`
		States  map[string]any `nbt:"states"`
		Version int32          `nbt:"version"`
	}{name, map[string]any{"facing": int32(2), "lit": uint8(1)}, version}, nbt.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMapBlocksDiskPalettesAndDimensions(t *testing.T) {
	dir := makeWorld(t)
	// Version 9, one layer, one bit per cell, followed by two disk NBT states.
	section := []byte{9, 1, 0, 2}
	words := make([]byte, 128*4)
	binary.LittleEndian.PutUint32(words[(257/32)*4:], 1<<(257%32))
	binary.LittleEndian.PutUint32(words[(4095/32)*4:], 1<<31)
	section = append(section, words...)
	section = binary.LittleEndian.AppendUint32(section, 2)
	stone := diskState(t, "minecraft:stone", 1)
	section = append(section, stone...)
	section = append(section, diskState(t, "example:custom", 1)...)
	customKey := make([]byte, 14)
	binary.LittleEndian.PutUint32(customKey[8:], 99)
	customKey[12] = '/'
	badKey := append(make([]byte, 8), '/', 1)
	updateRecords(t, dir, map[string][]byte{
		string(append(make([]byte, 8), ',')):    {42},
		string(append(make([]byte, 8), '/', 0)): section,
		string(customKey):                       {9, 1, 0, 0, 10, 0, 0, 0},
		string(badKey):                          {9, 0, 2},
	})
	before := treeDigest(t, dir)
	var sections []BlockSection
	report, err := MapBlocks(context.Background(), dir, func(s BlockSection) error { sections = append(sections, s); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if report.Sections != 2 || len(report.Dimensions) != 2 || report.Dimensions[1].MinY != nil || len(report.Issues) != 2 || report.UnresolvedStates != 2 {
		t.Fatalf("report: %+v", report)
	}
	var found bool
	for _, s := range sections {
		if s.Address.Dimension != 0 {
			continue
		}
		l := s.Layers[0]
		if len(l.Indices) != 4096 || l.Indices[257] != 1 || l.Indices[4095] != 1 || l.Indices[256] != 0 || l.Palette[1].Status != "unresolved_registry" || !bytes.Equal(l.Palette[0].Raw, stone) {
			t.Fatalf("layer: %+v", l.Palette)
		}
		found = true
	}
	if !found || before != treeDigest(t, dir) {
		t.Fatal("missing section or modified source")
	}
}

func TestDecodeLayerRejectsMalformedAndPreservesUnresolved(t *testing.T) {
	for _, b := range [][]byte{nil, {1}, {14}, {2, 0}, {0, 10, 0}} {
		if _, _, err := decodeLayer(b); err == nil {
			t.Errorf("accepted %v", b)
		}
	}
	raw := diskState(t, "minecraft:unknown", 1)
	layer, used, err := decodeLayer(append([]byte{0}, raw...))
	if err != nil || used != len(raw)+1 || len(layer.Indices) != 0 || layer.Palette[0].Status != "unresolved_registry" {
		t.Fatalf("uniform: %+v %v", layer, err)
	}
	bad := make([]byte, 1+128*4+4+len(raw))
	bad[0], bad[1] = 2, 1
	binary.LittleEndian.PutUint32(bad[1+128*4:], 1)
	copy(bad[1+128*4+4:], raw)
	if _, _, err := decodeLayer(bad); err == nil {
		t.Fatal("accepted invalid palette index")
	}
}
