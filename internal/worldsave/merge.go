package worldsave

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
)

// MergeSource selects a save and an explicit block-coordinate offset.
type MergeSource struct {
	Path   string
	Offset [3]int32
}

type MergeInput struct {
	SourceID       string            `json:"source_id"`
	Offset         [3]int32          `json:"offset"`
	OmittedRecords map[string]uint64 `json:"omitted_records"`
}

type MergeReport struct {
	Status                  string       `json:"status"`
	Reason                  string       `json:"reason,omitempty"`
	Precedence              string       `json:"precedence"`
	Sources                 []MergeInput `json:"sources"`
	Sections                uint64       `json:"sections"`
	Actors                  uint64       `json:"actors"`
	OverlapCells            uint64       `json:"overlap_cells"`
	ConflictingCells        uint64       `json:"conflicting_cells"`
	ActorConflicts          uint64       `json:"actor_conflicts"`
	SuppressedBlockEntities uint64       `json:"suppressed_block_entities"`
}

// MergedSection uses zero for an unobserved cell and one-based source indices.
// Layer indices are -1 where a source did not provide that layer.
type MergedSection struct {
	Address Address       `json:"address"`
	Sources []uint16      `json:"sources"`
	Layers  []MergedLayer `json:"layers"`
}
type MergedLayer struct {
	Palette []BlockState `json:"palette"`
	Indices []int32      `json:"indices"`
}

// MergedActor retains the original NBT and projects the translated position.
type MergedActor struct {
	Source        uint16      `json:"source"`
	Original      Actor       `json:"original"`
	Chunk         Address     `json:"chunk"`
	Position      *[3]float64 `json:"position,omitempty"`
	BlockPosition *[3]int32   `json:"block_position,omitempty"`
}

type mergeKey struct {
	dim, x, z int32
	y         int8
}
type mergeSection struct {
	owners [4096]uint16
	layers []*[4096]uint32
}
type mergedActorKey struct {
	kind         uint8
	id           int64
	dim, x, y, z int32
}

// Merge validates every input before emitting a deterministic, source-aware
// intermediate. Offsets are in blocks and may cross chunk boundaries.
func Merge(ctx context.Context, inputs []MergeSource, precedence string, sectionOut func(MergedSection) error, actorOut func(MergedActor) error) (report MergeReport, err error) {
	report = MergeReport{Status: "validating", Precedence: precedence, Sources: []MergeInput{}}
	defer func() {
		if err != nil {
			report.Reason = err.Error()
			if report.Status == "emitting" {
				report.Status = "failed"
			} else {
				report.Status = "rejected"
			}
		}
	}()
	if len(inputs) < 2 || len(inputs) > 16 || (precedence != "first" && precedence != "last") {
		return report, errors.New("merge requires 2 to 16 sources and first or last precedence")
	}
	sections := map[mergeKey]*mergeSection{}
	actors := map[mergedActorKey]MergedActor{}
	palette := []BlockState{}
	paletteIndex := map[string]uint32{}
	var paletteVersion *int32
	var paletteBytes, actorBytes int64
	layerPages := 0
	var worldVersion any
	for index, input := range inputs {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if input.Path == "" {
			return report, errors.New("each merge source requires a path")
		}
		owner := uint16(index + 1) // #nosec G115 -- At most 16 sources.
		blocks, err := MapBlocks(ctx, input.Path, func(s BlockSection) error {
			if dimensionBounds(s.Address.Dimension).MinY == nil {
				return errors.New("unsupported dimension bounds")
			}
			if len(s.Layers) == 0 {
				return nil
			}
			layers := make([][]uint32, len(s.Layers))
			for l, layer := range s.Layers {
				for _, state := range layer.Palette {
					if state.Status != "recorded" {
						return errors.New("unresolved block registry")
					}
					if paletteVersion == nil {
						v := state.Version
						paletteVersion = &v
					} else if *paletteVersion != state.Version {
						return errors.New("incompatible block palette versions")
					}
					key, err := stateIdentity(state)
					if err != nil {
						return err
					}
					id, ok := paletteIndex[key]
					if !ok {
						if len(palette) >= 65536 || paletteBytes+int64(len(state.Raw)+len(key)) > 32<<20 {
							return errors.New("merge palette limit exceeded")
						}
						palette = append(palette, state)
						id = uint32(len(palette)) // #nosec G115 -- Bounded palette.
						paletteIndex[key] = id
						paletteBytes += int64(len(state.Raw) + len(key))
					}
					layers[l] = append(layers[l], id)
				}
			}
			bounds := dimensionBounds(s.Address.Dimension)
			for cell := 0; cell < 4096; cell++ {
				if cell%256 == 0 {
					if err := ctx.Err(); err != nil {
						return err
					}
				}
				x := int64(s.Address.X)*16 + int64(cell>>8) + int64(input.Offset[0])
				z := int64(s.Address.Z)*16 + int64((cell>>4)&15) + int64(input.Offset[2])
				y := int64(*s.Address.SectionY)*16 + int64(cell&15) + int64(input.Offset[1])
				if x>>4 < math.MinInt32 || x>>4 > math.MaxInt32 || z>>4 < math.MinInt32 || z>>4 > math.MaxInt32 || y < int64(*bounds.MinY) || y >= int64(*bounds.MaxYExclusive) {
					return errors.New("translated block outside supported dimension bounds")
				}
				key := mergeKey{dim: s.Address.Dimension, x: int32(x >> 4), z: int32(z >> 4), y: int8(y >> 4)} // #nosec G115 -- Bounds checked above.
				section := sections[key]
				if section == nil {
					if len(sections) >= 4096 {
						return errors.New("merge section limit exceeded")
					}
					section = &mergeSection{}
					sections[key] = section
				}
				for len(section.layers) < len(layers) {
					if layerPages >= 8192 {
						return errors.New("merge layer limit exceeded")
					}
					section.layers = append(section.layers, new([4096]uint32))
					layerPages++
				}
				target := int((x&15)<<8 | (z&15)<<4 | (y & 15))
				if old := section.owners[target]; old != 0 {
					if old == owner {
						return errors.New("duplicate source block coordinates")
					}
					report.OverlapCells++
					different := false
					for l, page := range section.layers {
						var next uint32
						if l < len(layers) {
							next = layerCell(s.Layers[l], layers[l], cell)
						}
						if page[target] != next {
							different = true
						}
					}
					if different {
						report.ConflictingCells++
					}
					if precedence == "first" {
						continue
					}
				}
				section.owners[target] = owner
				for l, page := range section.layers {
					page[target] = 0
					if l < len(layers) {
						page[target] = layerCell(s.Layers[l], layers[l], cell)
					}
				}
			}
			return nil
		})
		if err != nil {
			return report, fmt.Errorf("source %d blocks: %w", index+1, err)
		}
		if len(blocks.Issues) != 0 || blocks.OmittedIssues != 0 || blocks.UnresolvedStates != 0 {
			return report, fmt.Errorf("source %d has unsupported blocks or dimensions", index+1)
		}
		for _, d := range blocks.Dimensions {
			if d.MinY == nil {
				return report, fmt.Errorf("source %d has unsupported dimension %d", index+1, d.ID)
			}
		}
		version, present := blocks.Read.SourceID, blocks.Read.Status == "complete"
		if version == "" || !present {
			return report, errors.New("source read incomplete")
		}
		// Compare optional world versions separately from the supported storage version.
		var meta Metadata
		omitted := map[string]uint64{}
		metaRead, err := Read(ctx, input.Path, func(s Source) error { meta = s.Metadata; return nil }, func(r Record) error {
			switch r.Type {
			case "subchunk", "actor", "actor_digest", "legacy_entities", "block_entities":
			default:
				omitted[r.Type]++
			}
			return nil
		})
		if err != nil {
			return report, err
		}
		if metaRead.SourceID != version {
			return report, errors.New("source changed during merge")
		}
		if index == 0 {
			worldVersion = meta.Fields["WorldVersion"]
		} else if worldVersion != meta.Fields["WorldVersion"] {
			return report, errors.New("incompatible world versions")
		}
		report.Sources = append(report.Sources, MergeInput{SourceID: version, Offset: input.Offset, OmittedRecords: omitted})
		actorReport, err := MapActors(ctx, input.Path, func(a Actor) error {
			if a.Status != "recorded" || a.Chunk == nil {
				return errors.New("unresolved actor")
			}
			translated, key, err := translateActor(a, owner, input.Offset)
			if err != nil {
				return err
			}
			if old, ok := actors[key]; ok {
				if old.Source == owner {
					return errors.New("duplicate actor identity within source")
				}
				report.ActorConflicts++
				if precedence == "first" {
					return nil
				}
				actorBytes -= int64(len(old.Original.NBT))
			} else if len(actors) >= 65536 {
				return errors.New("merge actor limit exceeded")
			}
			actorBytes += int64(len(a.NBT))
			if actorBytes > 64<<20 {
				return errors.New("merge actor byte limit exceeded")
			}
			actors[key] = translated
			return nil
		})
		if err != nil {
			return report, fmt.Errorf("source %d actors: %w", index+1, err)
		}
		if actorReport.Read.SourceID != version || len(actorReport.Issues) != 0 || actorReport.OmittedIssues != 0 || actorReport.Unresolved != 0 {
			return report, fmt.Errorf("source %d changed or has unsupported actors", index+1)
		}
	}
	// A block entity cannot survive an overlay that selected another source's block.
	for key, actor := range actors {
		if key.kind != 1 {
			continue
		}
		section := sections[mergeKey{dim: key.dim, x: key.x >> 4, z: key.z >> 4, y: int8(key.y >> 4)}] // #nosec G115 -- Block Y was checked against dimension bounds.
		if section == nil {
			continue
		}
		cell := int((key.x&15)<<8 | (key.z&15)<<4 | (key.y & 15))
		if owner := section.owners[cell]; owner != 0 && owner != actor.Source {
			delete(actors, key)
			report.SuppressedBlockEntities++
		}
	}
	keys := make([]mergeKey, 0, len(sections))
	report.Status = "emitting"
	for k := range sections {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, compareMergeKey)
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		section := sections[key]
		address := Address{X: key.x, Z: key.z, Dimension: key.dim, SectionY: &key.y}
		out := MergedSection{Address: address, Sources: slices.Clone(section.owners[:])}
		for _, page := range section.layers {
			layer := MergedLayer{Indices: make([]int32, 4096)}
			local := map[uint32]int32{}
			for i, id := range page {
				if id == 0 {
					layer.Indices[i] = -1
					continue
				}
				v, ok := local[id]
				if !ok {
					v = int32(len(layer.Palette))
					local[id] = v
					layer.Palette = append(layer.Palette, palette[id-1])
				} // #nosec G115 -- Bounded palette.
				layer.Indices[i] = v
			}
			out.Layers = append(out.Layers, layer)
		}
		if sectionOut != nil {
			if err := sectionOut(out); err != nil {
				return report, err
			}
		}
		report.Sections++
	}
	actorKeys := make([]mergedActorKey, 0, len(actors))
	for key := range actors {
		actorKeys = append(actorKeys, key)
	}
	slices.SortFunc(actorKeys, compareActorKey)
	for _, key := range actorKeys {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if actorOut != nil {
			if err := actorOut(actors[key]); err != nil {
				return report, err
			}
		}
		report.Actors++
	}
	report.Status = "complete"
	return report, nil
}

func layerCell(layer BlockLayer, palette []uint32, cell int) uint32 {
	if len(layer.Indices) == 0 {
		return palette[0]
	}
	return palette[layer.Indices[cell]]
}

func stateIdentity(s BlockState) (string, error) {
	type property struct {
		Type  string `json:"type"`
		Value any    `json:"value"`
	}
	p := make(map[string]property, len(s.States))
	for k, v := range s.States {
		switch v.(type) {
		case uint8, int32, string:
			p[k] = property{Type: fmt.Sprintf("%T", v), Value: v}
		default:
			return "", errors.New("unsupported block property")
		}
	}
	b, err := json.Marshal(struct {
		Name    string              `json:"name"`
		Version int32               `json:"version"`
		States  map[string]property `json:"states"`
	}{s.Name, s.Version, p})
	return string(b), err
}

func compareMergeKey(a, b mergeKey) int {
	return cmp.Or(cmp.Compare(a.dim, b.dim), cmp.Compare(a.x, b.x), cmp.Compare(a.z, b.z), cmp.Compare(a.y, b.y))
}

func compareActorKey(a, b mergedActorKey) int {
	return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.id, b.id), cmp.Compare(a.dim, b.dim), cmp.Compare(a.x, b.x), cmp.Compare(a.y, b.y), cmp.Compare(a.z, b.z))
}

func translateActor(a Actor, owner uint16, offset [3]int32) (MergedActor, mergedActorKey, error) {
	out := MergedActor{Source: owner, Original: a}
	key := mergedActorKey{}
	if a.Chunk == nil {
		return out, key, errors.New("actor has no chunk")
	}
	dim := a.Chunk.Dimension
	if dimensionBounds(dim).MinY == nil {
		return out, key, errors.New("unsupported actor dimension")
	}
	if a.Kind == "block_entity" {
		if a.BlockPosition == nil {
			return out, key, errors.New("missing block position")
		}
		var p [3]int32
		for i, n := range *a.BlockPosition {
			v := int64(n) + int64(offset[i])
			if v < math.MinInt32 || v > math.MaxInt32 {
				return out, key, errors.New("translated block entity out of range")
			}
			p[i] = int32(v) // #nosec G115 -- Checked above.
		}
		bounds := dimensionBounds(dim)
		if p[1] < *bounds.MinY || p[1] >= *bounds.MaxYExclusive {
			return out, key, errors.New("translated block entity outside dimension bounds")
		}
		out.BlockPosition = &p
		out.Chunk = Address{X: p[0] >> 4, Z: p[2] >> 4, Dimension: dim}
		key = mergedActorKey{kind: 1, dim: dim, x: p[0], y: p[1], z: p[2]}
	} else {
		if a.Position == nil || a.UniqueID == nil {
			return out, key, errors.New("missing entity position or ID")
		}
		p := *a.Position
		for i := range p {
			p[i] += float64(offset[i])
		}
		x, z := math.Floor(p[0]/16), math.Floor(p[2]/16)
		if math.IsNaN(x) || math.IsNaN(z) || x < math.MinInt32 || x > math.MaxInt32 || z < math.MinInt32 || z > math.MaxInt32 {
			return out, key, errors.New("translated entity out of range")
		}
		out.Position = &p
		out.Chunk = Address{X: int32(x), Z: int32(z), Dimension: dim} // #nosec G115 -- Checked above.
		key = mergedActorKey{kind: 0, id: *a.UniqueID}
	}
	return out, key, nil
}
