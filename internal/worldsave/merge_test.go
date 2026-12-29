package worldsave

import (
	"context"
	"encoding/binary"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func mergeWorld(t *testing.T, name string, version int32) string {
	t.Helper()
	dir := makeWorld(t)
	section := append([]byte{9, 1, 0, 0}, diskState(t, name, version)...)
	digest := binary.LittleEndian.AppendUint64(nil, 10)
	updateRecords(t, dir, map[string][]byte{
		string(append(make([]byte, 8), ',')):               {42},
		string(append(make([]byte, 8), '/', 0)):            section,
		string(actorKey(10)):                               actorNBT(t, 10),
		string(append([]byte("digp"), make([]byte, 8)...)): digest,
	})
	return dir
}

func TestMergeOffsetsAndPrecedence(t *testing.T) {
	a, b := mergeWorld(t, "minecraft:stone", 1), mergeWorld(t, "minecraft:dirt", 1)
	beforeA, beforeB := treeDigest(t, a), treeDigest(t, b)
	inputs := []MergeSource{{Path: a}, {Path: b, Offset: [3]int32{1, 0, 0}}}
	for _, precedence := range []string{"first", "last"} {
		var sections []MergedSection
		var actors []MergedActor
		report, err := Merge(context.Background(), inputs, precedence, func(s MergedSection) error { sections = append(sections, s); return nil }, func(a MergedActor) error { actors = append(actors, a); return nil })
		if err != nil || report.Status != "complete" || report.Sections != 2 || report.OverlapCells != 3840 || report.ConflictingCells != 3840 || report.ActorConflicts != 1 || len(actors) != 1 {
			t.Fatalf("%s: %+v %v", precedence, report, err)
		}
		if sections[0].Sources[0] != 1 || sections[1].Sources[0] != 2 {
			t.Fatal("missing edge provenance")
		}
		want := uint16(1)
		if precedence == "last" {
			want = 2
		}
		if sections[0].Sources[256] != want || actors[0].Source != want {
			t.Fatalf("%s precedence not applied", precedence)
		}
		if actors[0].Position == nil || (*actors[0].Position)[0] != float64(want) {
			t.Fatal("actor offset not applied")
		}
	}
	if beforeA != treeDigest(t, a) || beforeB != treeDigest(t, b) {
		t.Fatal("merge modified input")
	}
}

func TestMergeRejectsIncompatibleInputsBeforeOutput(t *testing.T) {
	a := mergeWorld(t, "minecraft:stone", 1)
	for _, b := range []MergeSource{
		{Path: mergeWorld(t, "minecraft:dirt", 2)},
		{Path: mergeWorld(t, "example:custom", 1)},
		{Path: a, Offset: [3]int32{0, 320, 0}},
	} {
		called := false
		report, err := Merge(context.Background(), []MergeSource{{Path: a}, b}, "last", func(MergedSection) error { called = true; return nil }, nil)
		if err == nil || report.Status != "rejected" || report.Reason == "" || called {
			t.Fatalf("expected rejection: %+v %v", report, err)
		}
	}
	if report, err := Merge(context.Background(), nil, "", nil, nil); err == nil || report.Status != "rejected" {
		t.Fatalf("invalid arguments: %+v %v", report, err)
	}
}

func TestMergeSuppressesBlockEntityFromOverriddenSource(t *testing.T) {
	a, b := mergeWorld(t, "minecraft:stone", 1), mergeWorld(t, "minecraft:dirt", 1)
	block, err := nbt.MarshalEncoding(struct {
		ID string `nbt:"id"`
		X  int32  `nbt:"x"`
		Y  int32  `nbt:"y"`
		Z  int32  `nbt:"z"`
	}{"Chest", 1, 1, 2}, nbt.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	updateRecords(t, a, map[string][]byte{string(append(make([]byte, 8), '1')): block})
	report, err := Merge(context.Background(), []MergeSource{{Path: a}, {Path: b}}, "last", nil, nil)
	if err != nil || report.SuppressedBlockEntities != 1 || report.Actors != 1 {
		t.Fatalf("report %+v: %v", report, err)
	}
}
