package worldsave

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func actorNBT(t *testing.T, id int64) []byte {
	t.Helper()
	b, err := nbt.MarshalEncoding(struct {
		ID         int64  `nbt:"UniqueID"`
		Identifier string `nbt:"identifier"`
		Pos        []float32
		Extra      string
	}{id, "minecraft:pig", []float32{1, 64, 2}, "preserved"}, nbt.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func actorKey(id int64) []byte {
	return binary.LittleEndian.AppendUint64([]byte("actorprefix"), uint64(id)) // #nosec G115 -- Preserve signed test ID bits.
}

func TestMapActorsJoinsAndPreservesNBT(t *testing.T) {
	dir := makeWorld(t)
	actor := actorNBT(t, 10)
	legacy := actorNBT(t, 11)
	block, err := nbt.MarshalEncoding(struct {
		ID    string `nbt:"id"`
		X     int32  `nbt:"x"`
		Y     int32  `nbt:"y"`
		Z     int32  `nbt:"z"`
		Extra string
	}{"Chest", 1, 64, 2, "unknown"}, nbt.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	keys := binary.LittleEndian.AppendUint64(nil, 10)
	keys = binary.LittleEndian.AppendUint64(keys, 99)
	updateRecords(t, dir, map[string][]byte{
		string(append(make([]byte, 8), ',')):               {42},
		string(append(make([]byte, 8), '/', 0)):            {9, 0, 0},
		string(actorKey(10)):                               actor,
		string(actorKey(12)):                               actorNBT(t, 12),
		string(append([]byte("digp"), make([]byte, 8)...)): keys,
		string(append(make([]byte, 8), '2')):               append(bytes.Clone(legacy), legacy...),
		string(append(make([]byte, 8), '1')):               block,
	})
	before := treeDigest(t, dir)
	var actors []Actor
	report, err := MapActors(context.Background(), dir, func(a Actor) error { actors = append(actors, a); return nil })
	if err != nil || report.Entities != 4 || report.BlockEntities != 1 || report.Unresolved != 1 || len(report.Issues) != 2 {
		t.Fatalf("report %+v: %v", report, err)
	}
	var joined, chest bool
	for _, a := range actors {
		if a.SourceID != report.Read.SourceID {
			t.Fatal("missing source")
		}
		if a.Format == "actor_prefix" && a.UniqueID != nil && *a.UniqueID == 10 {
			joined = a.Chunk != nil && a.Position != nil && a.Status == "recorded" && bytes.Equal(a.NBT, actor)
		}
		if a.Kind == "block_entity" {
			chest = a.BlockPosition != nil && *a.BlockPosition == [3]int32{1, 64, 2} && a.Identifier == "Chest" && bytes.Equal(a.NBT, block)
		}
	}
	if !joined || !chest || before != treeDigest(t, dir) {
		t.Fatal("missing joined actor, block entity or source modified")
	}
}

func TestActorCompoundRejectsMalformedAndKeepsUnknown(t *testing.T) {
	for _, data := range [][]byte{nil, {10, 0, 0}, {10, 0, 0, 9, 0, 0, 3, 255, 255, 255, 127}} {
		if _, _, err := actorCompound(data, "entity"); err == nil {
			t.Errorf("accepted %v", data)
		}
	}
	raw := actorNBT(t, -2)
	a, n, err := actorCompound(append(bytes.Clone(raw), 0), "entity")
	if err != nil || n != len(raw) || a.UniqueID == nil || *a.UniqueID != -2 || a.Position == nil || !bytes.Equal(a.NBT, raw) {
		t.Fatalf("actor %+v: %v", a, err)
	}
}
