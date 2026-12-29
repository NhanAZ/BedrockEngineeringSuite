package bedrock

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func renderTestPack(t *testing.T, c color.RGBA) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "textures", "blocks"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"blocks.json":                   `{"stone":{"textures":{"up":"stone_top","side":"other"}},"demo:lamp":{"textures":"stone_top"}}`,
		"textures/terrain_texture.json": `{"texture_data":{"stone_top":{"textures":["textures/blocks/stone","textures/blocks/stone"]}}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var data bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "textures", "blocks", "stone.png"), data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestWorldRenderObservedPNG(t *testing.T) {
	w := testSave(t)
	air, err := w.palette.air.networkHash()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		pos protocol.BlockPos
		id  uint32
	}{
		{protocol.BlockPos{-7, 5, 8}, 0xffffffff},
		{protocol.BlockPos{32, 0, 0}, 2150698529},
		{protocol.BlockPos{-8, 8, 8}, air},
		{protocol.BlockPos{-6, 8, 8}, air},
	} {
		if err := w.patch(worldInput{sequence: 2}, 0, p.pos, 0, p.id); err != nil {
			t.Fatal(err)
		}
	}
	red, green := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}
	packs := []string{renderTestPack(t, red), renderTestPack(t, green)}
	var output bytes.Buffer
	report, err := w.RenderWorldPNG(context.Background(), &output, 0, packs)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&output)
	if err != nil || img.Bounds().Dx() != 64 || img.Bounds().Dy() != 16 {
		t.Fatal(img, err)
	}
	at := func(x, y int) color.RGBA {
		c, ok := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
		if !ok {
			t.Fatal("unexpected color model")
		}
		return c
	}
	if at(8, 8) != red || at(48, 0) != red || at(9, 8) != (color.RGBA{R: 255, B: 255, A: 255}) {
		t.Fatal("incorrect top texture, precedence or unresolved marker")
	}
	if report.ResolvedPixels != 2 || report.Unresolved != 1 || report.AirPixels != 1 || report.UnknownPixels != 64*16-4 ||
		report.MinChunk != [2]int32{-1, 0} || report.MaxChunk != [2]int32{2, 0} {
		t.Fatal(report)
	}
}

func TestWorldRenderCustomBlock(t *testing.T) {
	w := biomeTestWorld(t)
	var palette bytes.Buffer
	for _, name := range []string{"minecraft:air", "demo:lamp"} {
		palette.Write(worldTag(t, map[string]any{"name": name, "states": map[string]any{}, "version": int32(18168865)}))
	}
	if err := w.ReadBlockPalette(&palette); err != nil {
		t.Fatal(err)
	}
	hashed := true
	in := worldInput{mode: blockMode{hashes: &hashed}, sequence: 1}
	if err := w.bindRegistry(&in, []byte(`[{"Name":"demo:lamp","Properties":{}}]`)); err != nil {
		t.Fatal(err)
	}
	w.modes[in.flow] = in.mode
	id, err := w.palette.custom["demo:lamp"][0].networkHash()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.patch(in, 1000, protocol.BlockPos{0, 0, 0}, 0, id); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	report, err := w.RenderWorldPNG(context.Background(), &output, 1000, []string{renderTestPack(t, color.RGBA{B: 255, A: 255})})
	if err != nil || report.ResolvedPixels != 1 || report.Dimension != 1000 {
		t.Fatal(report, err)
	}
}

func TestWorldRenderBoundaries(t *testing.T) {
	w := testSave(t)
	if err := w.patch(worldInput{sequence: 2, flow: worldFlow{Session: "other"}}, 0, protocol.BlockPos{0, 0, 0}, 0, 1); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if _, err := w.RenderWorldPNG(context.Background(), &out, 0, nil); err == nil || out.Len() != 0 {
		t.Fatal("mixed flows accepted")
	}
	w = testSave(t)
	if err := w.patch(worldInput{sequence: 2}, 0, protocol.BlockPos{5000, 0, 0}, 0, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RenderWorldPNG(context.Background(), &out, 0, nil); err == nil || out.Len() != 0 {
		t.Fatal("oversized image accepted")
	}
	for _, raw := range []string{
		`{"textures":"../secret"}`,
		`{"textures":["textures/a","textures/b"]}`,
		`{"textures":[{"path":"textures/a","overlay_color":"#ffffff"}]}`,
	} {
		if atlasPath([]byte(raw)) != "" {
			t.Fatal("unsafe or ambiguous texture accepted", raw)
		}
	}
}
