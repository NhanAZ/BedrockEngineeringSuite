package bedrock

import (
	"fmt"

	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// dimensionRecord retains the wire values even when they cannot be used as
// section bounds. MaxY is inclusive and absent for a non-positive height.
type dimensionRecord struct {
	Capture  string    `json:"capture_id"`
	Flow     worldFlow `json:"flow"`
	Sequence uint64    `json:"sequence"`
	ID       int32     `json:"dimension"`
	Name     string    `json:"name"`
	MinY     int32     `json:"minimum_y"`
	Height   int32     `json:"height_range"`
	MaxY     *int64    `json:"maximum_y,omitempty"`
	Usable   bool      `json:"usable_for_sections"`
	Conflict bool      `json:"conflict,omitempty"`
}

type dimensionConflict struct{ id int32 }

func (e *dimensionConflict) Error() string {
	return fmt.Sprintf("conflicting bounds or names for dimension %d", e.id)
}

func (w *World) recordDimensionData(in worldInput, p *packet.DimensionData) error {
	if len(p.Definitions) > 8192 || len(w.dimensionRecords)+len(p.Definitions) > 8192 {
		return worldLimit("dimension_definitions", int64(len(w.dimensionRecords)+len(p.Definitions)), 8192, "definitions")
	}
	if w.dimensionDefs == nil {
		w.dimensionDefs = make(map[worldFlow]map[int32]dimensionRecord)
		w.dimensionNames = make(map[worldFlow]map[string]int32)
	}
	if w.dimensionDefs[in.flow] == nil {
		w.dimensionDefs[in.flow] = make(map[int32]dimensionRecord)
		w.dimensionNames[in.flow] = make(map[string]int32)
	}
	if w.pages != nil && w.savedDimensionDefs == nil {
		w.savedDimensionDefs = make(map[int32]dimensionRecord)
		w.savedDimensionNames = make(map[string]int32)
	}
	var conflict error
	for _, d := range p.Definitions {
		r := dimensionRecord{Capture: w.manifest.CaptureID, Flow: in.flow, Sequence: in.sequence,
			ID: d.DimensionType, Name: d.Name, MinY: d.MinimumY, Height: d.HeightRange}
		if in.sourceFlow != nil {
			r.Flow = *in.sourceFlow
		}
		if r.Height > 0 {
			maxY := int64(r.MinY) + int64(r.Height) - 1
			r.MaxY = &maxY
			// Section coordinates are signed bytes on disk and in sub-chunks.
			r.Usable = r.Name != "" && r.MinY%16 == 0 && r.Height%16 == 0 &&
				r.MinY >= -2048 && maxY <= 2047
		}
		same := func(old dimensionRecord) bool {
			return old.Name == r.Name && old.MinY == r.MinY && old.Height == r.Height && !old.Conflict
		}
		if old, ok := w.dimensionDefs[in.flow][r.ID]; ok && !same(old) {
			r.Conflict = true
		}
		if old, ok := w.savedDimensionDefs[r.ID]; w.pages != nil && ok && !same(old) {
			r.Conflict = true
		}
		if id, ok := w.dimensionNames[in.flow][r.Name]; r.Name != "" && ok && id != r.ID {
			r.Conflict = true
			old := w.dimensionDefs[in.flow][id]
			old.Usable, old.Conflict = false, true
			w.dimensionDefs[in.flow][id] = old
		}
		if id, ok := w.savedDimensionNames[r.Name]; w.pages != nil && r.Name != "" && ok && id != r.ID {
			r.Conflict = true
		}
		if low, count := biomeRange(r.ID); count != 0 && (r.MinY != low*16 || r.Height != count*16) {
			r.Conflict = true
		}
		if r.Conflict {
			r.Usable = false
			conflict = &dimensionConflict{id: r.ID}
		}
		w.dimensionRecords = append(w.dimensionRecords, r)
		w.dimensionDefs[in.flow][r.ID] = r
		if !r.Conflict && r.Name != "" {
			w.dimensionNames[in.flow][r.Name] = r.ID
		}
		if w.pages != nil && !r.Conflict {
			w.savedDimensionDefs[r.ID] = r
			if r.Name != "" {
				w.savedDimensionNames[r.Name] = r.ID
			}
		}
	}
	return conflict
}

func (w *World) dimensionRange(flow worldFlow, dim int32) (low, count int32) {
	if low, count = biomeRange(dim); count != 0 {
		return low, count
	}
	if r, ok := w.dimensionDefs[flow][dim]; ok && r.Usable && !r.Conflict {
		return r.MinY / 16, r.Height / 16
	}
	return 0, 0
}

type unresolvedDimension struct {
	Flow worldFlow `json:"flow"`
	ID   int32     `json:"dimension"`
}

func (w *World) unresolvedDimensions() []unresolvedDimension {
	var result []unresolvedDimension
	seen := map[unresolvedDimension]bool{}
	add := func(k sectionKey) {
		key := unresolvedDimension{k.Flow, k.Dimension}
		if _, count := w.dimensionRange(k.Flow, k.Dimension); count == 0 && !seen[key] {
			seen[key] = true
			result = append(result, key)
		}
	}
	for _, s := range w.order {
		add(s.sectionKey)
	}
	for _, k := range w.biomeOrder {
		add(k)
	}
	return result
}
