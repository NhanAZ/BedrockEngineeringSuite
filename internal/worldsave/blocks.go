package worldsave

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// BlockState retains the disk state without assigning a runtime ID.
type BlockState struct {
	Name    string         `json:"name,omitempty"`
	States  map[string]any `json:"states,omitempty"`
	Version int32          `json:"version,omitempty"`
	Status  string         `json:"status"`
	Raw     []byte         `json:"raw"`
}

// BlockLayer stores palette indices in x, z, y order. A uniform layer has no indices.
type BlockLayer struct {
	Palette []BlockState `json:"palette"`
	Indices []uint16     `json:"indices,omitempty"`
}

// BlockSection is a source-addressed subchunk, with all storage layers preserved.
type BlockSection struct {
	SourceID string       `json:"source_id"`
	Address  Address      `json:"address"`
	Version  byte         `json:"version"`
	Layers   []BlockLayer `json:"layers"`
}

type Dimension struct {
	ID            int32  `json:"id"`
	MinY          *int32 `json:"min_y,omitempty"`
	MaxYExclusive *int32 `json:"max_y_exclusive,omitempty"`
}

type RecordIssue struct {
	Reason    string `json:"reason"`
	KeySHA256 string `json:"key_sha256,omitempty"`
}

type BlockReport struct {
	Read             ReadReport    `json:"read"`
	Dimensions       []Dimension   `json:"dimensions"`
	Sections         uint64        `json:"sections"`
	UnresolvedStates uint64        `json:"unresolved_states"`
	Issues           []RecordIssue `json:"issues"`
	OmittedIssues    uint64        `json:"omitted_issues"`
}

func dimensionBounds(id int32) Dimension {
	d := Dimension{ID: id}
	var low, high int32
	switch id {
	case 0:
		low, high = -64, 320
	case 1:
		low, high = 0, 128
	case 2:
		low, high = 0, 256
	default:
		return d
	}
	d.MinY, d.MaxYExclusive = &low, &high
	return d
}

// MapBlocks decodes supported disk subchunks. Unknown dimensions and malformed
// sections are reported without fabricating blocks or discarding the raw source.
func MapBlocks(ctx context.Context, source string, visit func(BlockSection) error) (report BlockReport, err error) {
	report = BlockReport{Dimensions: []Dimension{}, Issues: []RecordIssue{}}
	dims := map[int32]Dimension{}
	issue := func(reason string, key []byte) {
		if len(report.Issues) >= 256 {
			report.OmittedIssues++
			return
		}
		i := RecordIssue{Reason: reason}
		if key != nil {
			sum := sha256.Sum256(key)
			i.KeySHA256 = hex.EncodeToString(sum[:])
		}
		report.Issues = append(report.Issues, i)
	}
	report.Read, err = Read(ctx, source, nil, func(r Record) error {
		if r.Address == nil {
			return nil
		}
		d, ok := dims[r.Address.Dimension]
		if !ok {
			if len(dims) >= 256 {
				issue("dimension_limit", nil)
				return nil
			}
			d = dimensionBounds(r.Address.Dimension)
			dims[d.ID] = d
			if d.MinY == nil {
				issue("unsupported_dimension_bounds", nil)
			}
		}
		if r.Type != "subchunk" {
			return nil
		}
		if d.MinY != nil && r.Address.SectionY != nil {
			y := int32(*r.Address.SectionY) * 16
			if y < *d.MinY || y >= *d.MaxYExclusive {
				issue("section_outside_dimension_bounds", r.Key)
				return nil
			}
		}
		section, err := decodeSection(r)
		if err != nil {
			issue(err.Error(), r.Key)
			return nil
		}
		for _, layer := range section.Layers {
			for _, state := range layer.Palette {
				if state.Status != "recorded" {
					report.UnresolvedStates++
				}
			}
		}
		report.Sections++
		if visit != nil {
			return visit(section)
		}
		return nil
	})
	for _, d := range dims {
		report.Dimensions = append(report.Dimensions, d)
	}
	slices.SortFunc(report.Dimensions, func(a, b Dimension) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return report, err
}

func decodeSection(r Record) (BlockSection, error) {
	var s BlockSection
	if r.Address == nil || r.Address.SectionY == nil || len(r.Value) < 2 {
		return s, errors.New("invalid_subchunk_header")
	}
	s.SourceID, s.Address, s.Version = r.SourceID, *r.Address, r.Value[0]
	pos := 2
	switch s.Version {
	case 8:
	case 9:
		if len(r.Value) < 3 || int8(r.Value[2]) != *r.Address.SectionY {
			return s, errors.New("subchunk_y_mismatch")
		} // #nosec G115 -- Signed section byte.
		pos++
	default:
		return s, errors.New("unsupported_subchunk_version")
	}
	if r.Value[1] > 16 {
		return s, errors.New("storage_layer_limit")
	}
	for range int(r.Value[1]) {
		layer, used, err := decodeLayer(r.Value[pos:])
		if err != nil {
			return s, err
		}
		pos += used
		s.Layers = append(s.Layers, layer)
	}
	if pos != len(r.Value) {
		return s, errors.New("trailing_subchunk_bytes")
	}
	return s, nil
}

func decodeLayer(data []byte) (layer BlockLayer, used int, err error) {
	if len(data) == 0 {
		return layer, 0, errors.New("truncated_storage")
	}
	if data[0]&1 != 0 {
		return layer, 0, errors.New("network_storage_in_disk_record")
	}
	width := int(data[0] >> 1)
	switch width {
	case 0, 1, 2, 3, 4, 5, 6, 8, 16:
	default:
		return layer, 0, errors.New("unsupported_storage_width")
	}
	pos := 1
	if width != 0 {
		per := 32 / width
		words := (4096 + per - 1) / per
		if len(data)-pos < words*4+4 {
			return layer, 0, errors.New("truncated_storage_words")
		}
		layer.Indices = make([]uint16, 4096)
		mask := uint32(1<<width) - 1
		for i := range layer.Indices {
			word := binary.LittleEndian.Uint32(data[pos+(i/per)*4:])
			layer.Indices[i] = uint16((word >> ((i % per) * width)) & mask) // #nosec G115 -- Width is at most 16.
		}
		pos += words * 4
	}
	count := uint32(1)
	if width != 0 {
		count = binary.LittleEndian.Uint32(data[pos:])
		pos += 4
	}
	if count == 0 || count > 4096 || (width != 0 && count > 1<<width) {
		return layer, 0, errors.New("invalid_palette_count")
	}
	for _, index := range layer.Indices {
		if uint32(index) >= count {
			return layer, 0, errors.New("palette_index_out_of_range")
		}
	}
	for range count {
		state, n, err := decodeBlockState(data[pos:])
		if err != nil {
			return layer, 0, err
		}
		pos += n
		layer.Palette = append(layer.Palette, state)
	}
	return layer, pos, nil
}

func decodeBlockState(data []byte) (state BlockState, used int, err error) {
	// Validate a bounded NBT compound before using the general NBT decoder.
	d := diskTags{data: data[:min(len(data), 16384)]}
	b, err := d.take(1)
	if err != nil || b[0] != 10 {
		return state, 0, errors.New("invalid_block_state_nbt")
	}
	if _, err := d.text(); err != nil {
		return state, 0, errors.New("invalid_block_state_nbt")
	}
	if err := d.value(10, 1); err != nil {
		return state, 0, errors.New("invalid_block_state_nbt")
	}
	state.Raw = bytes.Clone(data[:d.pos])
	state.Status = "unresolved_state"
	var fields map[string]any
	if err := nbt.UnmarshalEncoding(state.Raw, &fields, nbt.LittleEndian); err != nil {
		return state, 0, errors.New("invalid_block_state_nbt")
	}
	state.Name, _ = fields["name"].(string)
	state.States, _ = fields["states"].(map[string]any)
	state.Version, _ = fields["version"].(int32)
	namespace, name, qualified := strings.Cut(state.Name, ":")
	valid := len(fields) == 3 && qualified && namespace != "" && name != "" && state.States != nil && state.Version > 0
	for _, v := range state.States {
		switch v.(type) {
		case uint8, int32, string:
		default:
			valid = false
		}
	}
	if valid {
		state.Status = "recorded"
		if !strings.HasPrefix(state.Name, "minecraft:") || state.Name == "minecraft:unknown" {
			state.Status = "unresolved_registry"
		}
	}
	return state, d.pos, nil
}
