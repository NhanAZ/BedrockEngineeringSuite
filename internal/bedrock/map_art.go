package bedrock

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"maps"
	"math"
	"slices"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// MapArtReport joins observed map pixels to observed item frames.
type MapArtReport struct {
	CaptureID     string         `json:"capture_id"`
	Groups        []MapArtGroup  `json:"groups"`
	Unplaced      []MapArtFrame  `json:"unplaced_frames"`
	UnplacedTiles []mapIdentity  `json:"unplaced_tiles"`
	Tiles         []*mapTile     `json:"tiles"`
	Rejected      []mapRejection `json:"rejected"`
	WorldIssues   []worldIssue   `json:"world_issues"`
	MetadataOnly  int            `json:"metadata_only"`
	Limitations   []string       `json:"limitations,omitempty"`
}

type MapArtFrame struct {
	Flow      worldFlow `json:"flow"`
	Dimension int32     `json:"dimension"`
	Position  [3]int32  `json:"position"`
	Sequence  uint64    `json:"sequence"`
	MapID     *int64    `json:"map_id,string,omitempty"`
	Facing    *int32    `json:"facing,omitempty"`
	Rotation  *int32    `json:"rotation_degrees,omitempty"`
	Reason    string    `json:"reason,omitempty"`
}

type MapArtGroup struct {
	Flow      worldFlow     `json:"flow"`
	Dimension int32         `json:"dimension"`
	Facing    int32         `json:"facing"`
	Plane     int64         `json:"plane"`
	Origin    [2]int64      `json:"origin"`
	Frames    []MapArtFrame `json:"frames"`
	PNG       []byte        `json:"png_base64"`
	Mask      []byte        `json:"coverage_png_base64"`
}

type artPlane struct {
	flow        worldFlow
	dim, facing int32
	plane       int64
}

type artTile struct {
	frame MapArtFrame
	tile  *mapTile
	xy    [2]int64
}

// Coordinates are image-right and image-down as viewed from the frame's
// outward face. Horizontal faces use north as the top of the image.
func frameProjection(pos [3]int32, facing int32) ([2]int64, int64, bool) {
	x, y, z := int64(pos[0]), int64(pos[1]), int64(pos[2])
	switch facing {
	case 0:
		return [2]int64{-x, z}, -y, true
	case 1:
		return [2]int64{x, z}, y, true
	case 2:
		return [2]int64{-x, -y}, -z, true
	case 3:
		return [2]int64{x, -y}, z, true
	case 4:
		return [2]int64{z, -y}, -x, true
	case 5:
		return [2]int64{-z, -y}, x, true
	}
	return [2]int64{}, 0, false
}

func frameNumber(v any) (int32, bool) {
	switch n := v.(type) {
	case uint8:
		return int32(n), true
	case int16:
		return int32(n), true
	case int32:
		return n, true
	}
	return 0, false
}

func frameRotation(v any) (int32, bool) {
	switch n := v.(type) {
	case uint8:
		if n < 8 && n%2 == 0 {
			return int32(n) * 45, true
		}
	case float32:
		if n >= 0 && n < 360 && float32(math.Mod(float64(n), 90)) == 0 {
			return int32(n), true
		}
	}
	return 0, false
}

func (w *World) artFrame(s *sectionState, i int32, actor blockEntity, m *MapTextures) (MapArtFrame, *artTile, artPlane) {
	f := MapArtFrame{Flow: s.Flow, Dimension: s.Dimension, Position: actor.Position, Sequence: actor.Sequence}
	var data map[string]any
	if err := nbt.UnmarshalEncoding(actor.Disk, &data, nbt.LittleEndian); err != nil {
		f.Reason = "invalid frame NBT"
		return f, nil, artPlane{}
	}
	item, _ := data["Item"].(map[string]any)
	if item["Name"] != "minecraft:filled_map" {
		f.Reason = "frame does not contain a recognized filled map"
		return f, nil, artPlane{}
	}
	tag, _ := item["tag"].(map[string]any)
	id, ok := tag["map_uuid"].(int64)
	if !ok {
		f.Reason = "missing map UUID"
		return f, nil, artPlane{}
	}
	f.MapID = &id
	rotation, ok := frameRotation(data["ItemRotation"])
	if !ok {
		f.Reason = "missing or unsupported frame rotation"
		return f, nil, artPlane{}
	}
	f.Rotation = &rotation
	layer := s.Layers[0]
	if layer == nil || layer.sources[i] == 0 {
		f.Reason = "missing frame block state"
		return f, nil, artPlane{}
	}
	state := w.resolve(s.Flow, layer.ids[i])
	if state == nil || (state.Name != "minecraft:frame" && state.Name != "minecraft:glow_frame") {
		f.Reason = "unresolved frame block state"
		return f, nil, artPlane{}
	}
	facing, ok := frameNumber(state.States["facing_direction"])
	if !ok {
		f.Reason = "missing frame facing"
		return f, nil, artPlane{}
	}
	xy, plane, ok := frameProjection(actor.Position, facing)
	if !ok {
		f.Reason = "unsupported frame facing"
		return f, nil, artPlane{}
	}
	f.Facing = &facing
	if s.Dimension < 0 || s.Dimension > 255 {
		f.Reason = "dimension cannot be matched to map packet"
		return f, nil, artPlane{}
	}
	key := mapIdentity{Session: s.Flow.Session, Connection: s.Flow.Connection, Channel: s.Flow.Channel,
		Hop: s.Flow.Hop, Sender: s.Flow.Sender, Target: s.Flow.Target, Dimension: byte(s.Dimension), MapID: id}
	tile := m.byKey[key]
	if tile == nil || tile.pixels == nil {
		f.Reason = "no matching observed map texture"
		return f, nil, artPlane{}
	}
	return f, &artTile{frame: f, tile: tile, xy: xy}, artPlane{s.Flow, s.Dimension, facing, plane}
}

// StitchMapArt uses only frames with observed positions, facing, rotation and
// matching map data. Connected frames on the same plane form a group.
func (w *World) StitchMapArt(ctx context.Context, m *MapTextures) (MapArtReport, error) {
	report := MapArtReport{CaptureID: w.manifest.CaptureID, Groups: []MapArtGroup{}, Unplaced: []MapArtFrame{}, UnplacedTiles: []mapIdentity{}, Tiles: m.Tiles, Rejected: m.Rejected, MetadataOnly: m.MetadataOnly, Limitations: m.Limitations}
	if w.pages != nil {
		if len(w.sources) == 0 || len(w.inputs) != 0 {
			return report, errors.New("map art requires a finished world source")
		}
		w.pages.flush()
		if w.pages.err != nil {
			return report, w.pages.err
		}
		w.pages.sealed = true
	} else if err := w.reconstruct(ctx); err != nil {
		return report, err
	}
	report.WorldIssues = w.issues
	if err := m.EncodeImages(); err != nil {
		return report, err
	}
	var planes []artPlane
	byPlane := map[artPlane]map[[2]int64]*artTile{}
	used := map[*mapTile]bool{}
	frames := 0
	for _, s := range w.order {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if len(s.actors) == 0 {
			continue
		}
		w.pages.load(s)
		if w.pages != nil && w.pages.err != nil {
			return report, w.pages.err
		}
		for _, i := range slices.Sorted(maps.Keys(s.actors)) {
			a := s.actors[i]
			var head struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(a.NBT, &head); err != nil || (head.ID != "ItemFrame" && head.ID != "GlowItemFrame") {
				continue
			}
			frames++
			if frames > 4096 {
				return report, worldLimit("map_art_frames", int64(frames), 4096, "frames")
			}
			f, tile, plane := w.artFrame(s, i, a, m)
			if tile == nil {
				report.Unplaced = append(report.Unplaced, f)
				continue
			}
			if byPlane[plane] == nil {
				byPlane[plane] = map[[2]int64]*artTile{}
				planes = append(planes, plane)
			}
			byPlane[plane][tile.xy] = tile
		}
	}
	var total int64
	for _, plane := range planes {
		cells := byPlane[plane]
		var starts [][2]int64
		for xy := range cells {
			starts = append(starts, xy)
		}
		slices.SortFunc(starts, func(a, b [2]int64) int {
			if a[1] != b[1] {
				if a[1] < b[1] {
					return -1
				}
				return 1
			}
			if a[0] < b[0] {
				return -1
			}
			if a[0] > b[0] {
				return 1
			}
			return 0
		})
		for _, start := range starts {
			if cells[start] == nil {
				continue
			}
			queue := [][2]int64{start}
			component := []*artTile{}
			minXY, maxXY := start, start
			for len(queue) > 0 {
				xy := queue[0]
				queue = queue[1:]
				tile := cells[xy]
				if tile == nil {
					continue
				}
				delete(cells, xy)
				component = append(component, tile)
				for axis := range xy {
					minXY[axis], maxXY[axis] = min(minXY[axis], xy[axis]), max(maxXY[axis], xy[axis])
				}
				for _, delta := range [][2]int64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					queue = append(queue, [2]int64{xy[0] + delta[0], xy[1] + delta[1]})
				}
			}
			width, height := maxXY[0]-minXY[0]+1, maxXY[1]-minXY[1]+1
			if width > 32 || height > 32 || total+width*height > 1024 {
				for _, tile := range component {
					f := tile.frame
					f.Reason = "map art image limit"
					report.Unplaced = append(report.Unplaced, f)
				}
				continue
			}
			total += width * height
			group := MapArtGroup{Flow: plane.flow, Dimension: plane.dim, Facing: plane.facing, Plane: plane.plane, Origin: minXY}
			img := image.NewNRGBA(image.Rect(0, 0, int(width)*mapSide, int(height)*mapSide))
			mask := image.NewGray(img.Bounds())
			for _, tile := range component {
				group.Frames = append(group.Frames, tile.frame)
				used[tile.tile] = true
				x0, y0 := int(tile.xy[0]-minXY[0])*mapSide, int(tile.xy[1]-minXY[1])*mapSide
				rotation := *tile.frame.Rotation / 90
				for y := 0; y < mapSide; y++ {
					for x := 0; x < mapSide; x++ {
						dx, dy := x, y
						for turn := int32(0); turn < rotation; turn++ {
							dx, dy = mapSide-1-dy, dx
						}
						img.SetNRGBA(x0+dx, y0+dy, tile.tile.pixels.NRGBAAt(x, y))
						mask.SetGray(x0+dx, y0+dy, tile.tile.known.GrayAt(x, y))
					}
				}
			}
			var pixels, coverage bytes.Buffer
			if err := png.Encode(&pixels, img); err != nil {
				return report, err
			}
			if err := png.Encode(&coverage, mask); err != nil {
				return report, err
			}
			group.PNG, group.Mask = pixels.Bytes(), coverage.Bytes()
			report.Groups = append(report.Groups, group)
		}
	}
	for _, tile := range m.Tiles {
		if !used[tile] {
			report.UnplacedTiles = append(report.UnplacedTiles, tile.mapIdentity)
		}
	}
	return report, nil
}
