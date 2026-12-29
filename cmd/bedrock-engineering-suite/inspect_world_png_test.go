package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func TestInspectWorldPNG(t *testing.T) {
	root := saveFixture(t, "render", "garden", 0)
	dir := t.TempDir()
	palette := filepath.Join(dir, "states.nbt")
	var states bytes.Buffer
	for _, name := range []string{"minecraft:air", "minecraft:stone"} {
		if err := nbt.NewEncoder(&states).Encode(map[string]any{"name": name, "states": map[string]any{}, "version": int32(18168865)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(palette, states.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "textures", "blocks"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"blocks.json":                   `{"stone":{"textures":"stone"}}`,
		"textures/terrain_texture.json": `{"texture_data":{"stone":{"textures":"textures/blocks/stone"}}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	file, err := os.Create(filepath.Join(dir, "textures", "blocks", "stone.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(file, img)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	var output, diagnostics bytes.Buffer
	code := run([]string{"inspect", "--format", "world-png", "--block-palette", palette, "--texture-pack", dir, root}, &output, &diagnostics)
	if code != 0 || !strings.Contains(diagnostics.String(), `"kind":"world.render"`) ||
		!strings.Contains(diagnostics.String(), `"resolved_pixels":1`) {
		t.Fatal(code, diagnostics.String())
	}
	decoded, err := png.Decode(&output)
	if err != nil || color.RGBAModel.Convert(decoded.At(0, 0)) != (color.RGBA{R: 255, A: 255}) {
		t.Fatal("incorrect rendered PNG", err)
	}
	inspectOutput(t, root, 2, "--format", "world-png")
	inspectOutput(t, root, 2, "--format", "world", "--texture-pack", dir)
}
