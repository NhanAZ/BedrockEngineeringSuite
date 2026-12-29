package bedrock

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"slices"
)

// WorldRenderReport describes the coverage of a top-down observation image.
type WorldRenderReport struct {
	Dimension      int32    `json:"dimension"`
	MinChunk       [2]int32 `json:"min_chunk"`
	MaxChunk       [2]int32 `json:"max_chunk"`
	UnknownPixels  int      `json:"unknown_pixels"`
	AirPixels      int      `json:"observed_air_pixels"`
	ResolvedPixels int      `json:"resolved_pixels"`
	Unresolved     int      `json:"unresolved_texture_pixels"`
	TextureLimit   bool     `json:"texture_limit_reached"`
}

// RenderWorldPNG draws the highest observed primary block in each column.
// Missing observations and unresolved textures remain visible in the image.
func (w *World) RenderWorldPNG(ctx context.Context, out io.Writer, dimension int32, paths []string) (WorldRenderReport, error) {
	report := WorldRenderReport{Dimension: dimension}
	if w.pages != nil {
		if len(w.sources) == 0 || len(w.inputs) != 0 {
			return report, errors.New("paged world rendering requires a finished source")
		}
	} else {
		if err := w.reconstruct(ctx); err != nil {
			return report, err
		}
	}
	var sections []*sectionState
	var flow worldFlow
	for _, s := range w.order {
		if s.Dimension != dimension {
			continue
		}
		x, z := s.Position[0], s.Position[2]
		if len(sections) == 0 {
			flow = s.Flow
			report.MinChunk, report.MaxChunk = [2]int32{x, z}, [2]int32{x, z}
		} else {
			if flow != s.Flow {
				return report, errors.New("world rendering requires one flow, select a connection and hop")
			}
			report.MinChunk[0], report.MinChunk[1] = min(report.MinChunk[0], x), min(report.MinChunk[1], z)
			report.MaxChunk[0], report.MaxChunk[1] = max(report.MaxChunk[0], x), max(report.MaxChunk[1], z)
		}
		sections = append(sections, s)
	}
	if len(sections) == 0 {
		return report, errors.New("no observed sections in selected dimension")
	}
	width := (int64(report.MaxChunk[0]) - int64(report.MinChunk[0]) + 1) * 16
	height := (int64(report.MaxChunk[1]) - int64(report.MinChunk[1]) + 1) * 16
	if width > 4096 || height > 4096 {
		return report, worldLimit("render_extent", max(width, height), 4096, "pixels")
	}
	if w.pages != nil {
		w.pages.flush()
		if w.pages.err != nil {
			return report, w.pages.err
		}
		w.pages.sealed = true
	}
	packs, err := openTexturePacks(paths)
	if err != nil {
		return report, err
	}
	defer closeTexturePacks(packs)
	// Highest section first. A known air cell does not hide a lower observation.
	slices.SortFunc(sections, func(a, b *sectionState) int {
		return cmp.Compare(b.Position[1], a.Position[1])
	})
	img := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	kinds := make([]byte, int(width*height))
	for y := 0; y < int(height); y++ {
		for x := 0; x < int(width); x++ {
			c := color.RGBA{R: 48, G: 48, B: 48, A: 255}
			if (x/8+y/8)%2 != 0 {
				c = color.RGBA{R: 72, G: 72, B: 72, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	type result struct {
		color color.RGBA
		ok    bool
	}
	colors := map[string]result{}
	var budget textureBudget
	air := color.RGBA{R: 160, G: 200, B: 224, A: 255}
	missing := color.RGBA{R: 255, B: 255, A: 255}
	for _, s := range sections {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if w.pages != nil {
			w.pages.load(s)
			if w.pages.err != nil {
				return report, w.pages.err
			}
		}
		l := s.Layers[0]
		if l == nil && s.Air == 0 {
			continue
		}
		x0 := int((int64(s.Position[0]) - int64(report.MinChunk[0])) * 16)
		z0 := int((int64(s.Position[2]) - int64(report.MinChunk[1])) * 16)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				px, pz := x0+x, z0+z
				index := pz*int(width) + px
				if kinds[index] >= 2 {
					continue
				}
				if s.Air != 0 && kinds[index] == 0 {
					kinds[index] = 1
					img.SetRGBA(px, pz, air)
				}
				if l == nil {
					continue
				}
				for y := 15; y >= 0; y-- {
					cell := x<<8 | z<<4 | y
					if l.sources[cell] == 0 {
						continue
					}
					state := w.resolve(flow, l.ids[cell])
					if state != nil && (state.Name == "minecraft:air" || state.Name == "minecraft:cave_air" || state.Name == "minecraft:void_air") {
						if kinds[index] == 0 {
							kinds[index] = 1
							img.SetRGBA(px, pz, air)
						}
						continue
					}
					value := result{}
					if state != nil {
						var ok bool
						value, ok = colors[state.Name]
						if !ok {
							if len(colors) >= 4096 {
								budget.limited = true
							} else {
								value.color, value.ok = textureColor(packs, state.Name, &budget)
								colors[state.Name] = value
							}
						}
					}
					if value.ok {
						kinds[index] = 2
						img.SetRGBA(px, pz, value.color)
					} else {
						kinds[index] = 3
						img.SetRGBA(px, pz, missing)
					}
					break
				}
			}
		}
	}
	for _, kind := range kinds {
		switch kind {
		case 0:
			report.UnknownPixels++
		case 1:
			report.AirPixels++
		case 2:
			report.ResolvedPixels++
		case 3:
			report.Unresolved++
		default:
			return report, fmt.Errorf("invalid render coverage %d", kind)
		}
	}
	report.TextureLimit = budget.limited
	if err := ctx.Err(); err != nil {
		return report, err
	}
	return report, png.Encode(out, img)
}
