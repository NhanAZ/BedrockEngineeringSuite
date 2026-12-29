package bedrock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

type texturePack struct {
	root   *os.Root
	blocks map[string]json.RawMessage
	atlas  map[string]json.RawMessage
}

func readTextureJSON(root *os.Root, name string, dest any) error {
	f, err := root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, (32<<20)+1))
	if err != nil {
		return err
	}
	if len(data) > 32<<20 {
		return fmt.Errorf("%s exceeds 32 MiB", name)
	}
	return json.Unmarshal(data, dest)
}

func openTexturePacks(paths []string) ([]texturePack, error) {
	if len(paths) > 16 {
		return nil, errors.New("at most 16 texture packs are supported")
	}
	var packs []texturePack
	for _, dir := range paths {
		root, err := os.OpenRoot(dir)
		if err != nil {
			closeTexturePacks(packs)
			return nil, err
		}
		p := texturePack{root: root}
		var atlas struct {
			Data map[string]json.RawMessage `json:"texture_data"`
		}
		if err = readTextureJSON(root, "blocks.json", &p.blocks); err == nil {
			err = readTextureJSON(root, "textures/terrain_texture.json", &atlas)
		}
		p.atlas = atlas.Data
		packs = append(packs, p)
		if err != nil {
			closeTexturePacks(packs)
			return nil, fmt.Errorf("texture pack %s: %w", dir, err)
		}
	}
	return packs, nil
}

func closeTexturePacks(packs []texturePack) {
	for _, p := range packs {
		_ = p.root.Close()
	}
}

func topTexture(raw json.RawMessage) string {
	var name string
	if json.Unmarshal(raw, &name) == nil {
		return name
	}
	var faces map[string]string
	if json.Unmarshal(raw, &faces) == nil {
		if name = faces["up"]; name == "" {
			name = faces["*"]
		}
	}
	return name
}

// Atlas entries may repeat one path. Distinct variants and overlays require
// game-specific selection or tinting and remain unresolved.
func atlasPath(raw json.RawMessage) string {
	var entry struct {
		Textures json.RawMessage `json:"textures"`
	}
	if json.Unmarshal(raw, &entry) != nil {
		return ""
	}
	var variants []json.RawMessage
	if json.Unmarshal(entry.Textures, &variants) != nil {
		variants = []json.RawMessage{entry.Textures}
	}
	var result string
	for _, variant := range variants {
		var name string
		if json.Unmarshal(variant, &name) != nil {
			var obj struct {
				Path string `json:"path"`
			}
			var fields map[string]json.RawMessage
			if json.Unmarshal(variant, &obj) != nil || json.Unmarshal(variant, &fields) != nil || len(fields) != 1 {
				return ""
			}
			name = obj.Path
		}
		if name == "" || result != "" && result != name {
			return ""
		}
		result = name
	}
	if !fs.ValidPath(result) || strings.ContainsAny(result, `\:`) || !strings.HasPrefix(result, "textures/") {
		return ""
	}
	return result
}

type textureBudget struct {
	bytes, pixels int64
	limited       bool
}

func textureColor(packs []texturePack, block string, budget *textureBudget) (color.RGBA, bool) {
	if budget.limited {
		return color.RGBA{}, false
	}
	var alias string
	for _, p := range packs {
		raw, ok := p.blocks[block]
		if !ok && strings.HasPrefix(block, "minecraft:") {
			raw, ok = p.blocks[strings.TrimPrefix(block, "minecraft:")]
		}
		if ok {
			var definition struct {
				Textures json.RawMessage `json:"textures"`
			}
			if json.Unmarshal(raw, &definition) == nil {
				alias = topTexture(definition.Textures)
			}
			break
		}
	}
	if alias == "" {
		return color.RGBA{}, false
	}
	var file string
	for _, p := range packs {
		if raw, ok := p.atlas[alias]; ok {
			file = atlasPath(raw)
			break
		}
	}
	if file == "" {
		return color.RGBA{}, false
	}
	if ext := path.Ext(file); ext == "" {
		file += ".png"
	} else if ext != ".png" {
		return color.RGBA{}, false
	}
	for _, p := range packs {
		f, err := p.root.Open(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return color.RGBA{}, false
		}
		data, err := io.ReadAll(io.LimitReader(f, (16<<20)+1))
		_ = f.Close()
		if err != nil || len(data) > 16<<20 {
			return color.RGBA{}, false
		}
		budget.bytes += int64(len(data))
		if budget.bytes > 256<<20 {
			budget.limited = true
			return color.RGBA{}, false
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1024 || cfg.Height > 1024 {
			return color.RGBA{}, false
		}
		budget.pixels += int64(cfg.Width * cfg.Height)
		if budget.pixels > 64<<20 {
			budget.limited = true
			return color.RGBA{}, false
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return color.RGBA{}, false
		}
		var red, green, blue, alpha uint64
		for y := 0; y < cfg.Height; y++ {
			for x := 0; x < cfg.Width; x++ {
				r, g, b, a := img.At(x, y).RGBA()
				red += uint64(r)
				green += uint64(g)
				blue += uint64(b)
				alpha += uint64(a)
			}
		}
		if alpha == 0 {
			return color.RGBA{}, false
		}
		// PNG's premultiplied channels do not exceed alpha.
		return color.RGBA{R: uint8(red * 255 / alpha), G: uint8(green * 255 / alpha), B: uint8(blue * 255 / alpha), A: 255}, true //nolint:gosec // Each ratio is at most 255.
	}
	return color.RGBA{}, false
}
