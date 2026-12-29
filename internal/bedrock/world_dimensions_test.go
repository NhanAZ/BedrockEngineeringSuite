package bedrock

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func testDimension(minY, height int32) *packet.DimensionData {
	return &packet.DimensionData{Definitions: []protocol.DimensionDefinition{{
		Name: "demo:sky", DimensionType: 1000, MinimumY: minY, HeightRange: height,
	}}}
}

func TestWorldDimensionBounds(t *testing.T) {
	w := biomeTestWorld(t)
	flow := worldFlow{Session: "synthetic"}
	in := composedInput(t, 3, testDimension(-32, 64))
	in.flow = flow
	if err := w.apply(in); err != nil {
		t.Fatal(err)
	}
	if low, count := w.dimensionRange(flow, 1000); low != -2 || count != 4 {
		t.Fatal(low, count)
	}
	if r := w.dimensionRecords[0]; r.MaxY == nil || *r.MaxY != 31 || !r.Usable || r.Sequence != 3 {
		t.Fatal(r)
	}
	p := &packet.LevelChunk{Dimension: 1000, ClientBiomeUpdate: true, RawPayload: []byte{1, 10, 255, 255, 255}}
	if err := w.column(in, p); err != nil || len(w.biomes) != 4 {
		t.Fatal("custom biome sections", err)
	}
	if low, count := w.dimensionRange(worldFlow{}, 1000); count != 0 || low != 0 {
		t.Fatal("bounds leaked to another flow")
	}
	in = composedInput(t, 4, testDimension(-32, 32))
	in.flow = flow
	var conflict *dimensionConflict
	if err := w.apply(in); !errors.As(err, &conflict) {
		t.Fatal("expected conflict", err)
	}
	if _, count := w.dimensionRange(flow, 1000); count != 0 {
		t.Fatal("conflicting bounds remained usable")
	}
}

func TestWorldDimensionUnusableBounds(t *testing.T) {
	for _, bounds := range [][2]int32{{0, 0}, {-31, 64}, {0, 31}, {2048, 16}, {2147483640, 64}} {
		w := biomeTestWorld(t)
		if err := w.apply(composedInput(t, 1, testDimension(bounds[0], bounds[1]))); err != nil {
			t.Fatal(err)
		}
		if _, count := w.dimensionRange(worldFlow{}, 1000); count != 0 {
			t.Fatal("unsupported bounds accepted", bounds)
		}
		if bounds[1] == 0 && w.dimensionRecords[0].MaxY != nil {
			t.Fatal("invented maximum")
		}
	}
}

func TestWorldDimensionComposition(t *testing.T) {
	w := biomeTestWorld(t)
	if err := w.EnablePaging(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	hashed, dim := false, int32(0)
	start := worldInput{id: packet.IDStartGame, sequence: 1, dimension: &dim,
		mode: blockMode{hashes: &hashed}, identity: sourceIdentity{named: true}}
	for i, bounds := range [][2]int32{{-32, 64}, {-32, 64}, {0, 0}, {-32, 32}} {
		manifest := w.manifest
		manifest.CaptureID = []string{"first", "second", "missing", "conflict"}[i]
		if i == 0 {
			w.manifest = manifest
		} else if err := w.NextSource(manifest); err != nil {
			t.Fatal(err)
		}
		start.flow = worldFlow{Session: manifest.CaptureID}
		w.inputs = []worldInput{start}
		if i != 2 {
			def := composedInput(t, 2, testDimension(bounds[0], bounds[1]))
			def.flow = start.flow
			w.inputs = append(w.inputs, def)
		}
		err := w.FinishSource(nil)
		if i == 3 {
			var conflict *dimensionConflict
			if !errors.As(err, &conflict) {
				t.Fatal("expected cross-source conflict", err)
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		_, count := w.dimensionRange(w.saveFlow, 1000)
		if (i == 2 && count != 0) || (i != 2 && count != 4) {
			t.Fatal("source bounds leaked or lost", i, count)
		}
	}
	if len(w.sources) != 3 || len(w.dimensionRecords) != 3 ||
		w.dimensionRecords[1].Capture != "second" || w.dimensionRecords[1].Flow.Session != "second" {
		t.Fatal("dimension provenance lost", w.dimensionRecords)
	}
}

func TestWorldDimensionSaveBoundary(t *testing.T) {
	w := testSave(t)
	if err := w.recordDimensionData(worldInput{sequence: 4}, testDimension(-32, 64)); err != nil {
		t.Fatal(err)
	}
	b, err := w.prepareSave()
	if err != nil || len(b.report.DimensionBounds) != 1 {
		t.Fatal("missing exported bounds", err)
	}
	var summary bytes.Buffer
	if err := json.NewEncoder(&summary).Encode(b.report); err != nil ||
		!strings.Contains(summary.String(), `"maximum_y":31`) {
		t.Fatal(summary.String(), err)
	}
	if err := w.patch(worldInput{sequence: 5}, 1000, protocol.BlockPos{0, 0, 0}, 0, 2150698529); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := w.WriteMCWorld(&archive, io.Discard); err == nil ||
		!strings.Contains(err.Error(), "cannot encode custom dimension 1000") || archive.Len() != 0 {
		t.Fatal("unsupported save accepted", err)
	}
}
