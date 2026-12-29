package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/buildinfo"
	"github.com/klauspost/compress/s2"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestImportedBTCPMapAndSkinViews(t *testing.T) {
	oldCommit := buildinfo.Commit
	buildinfo.Commit = strings.Repeat("a", 40)
	t.Cleanup(func() { buildinfo.Commit = oldCommit })
	mapPacket := &packet.ClientBoundMapItemData{
		MapID: 42, Width: protocol.Option(int32(1)), Height: protocol.Option(int32(1)),
		XOffset: protocol.Option(int32(2)), YOffset: protocol.Option(int32(3)),
		Pixels: protocol.Option([]color.RGBA{{R: 11, G: 12, B: 13, A: 14}}),
	}
	skin := &packet.PlayerSkin{Skin: protocol.Skin{SkinID: "test", SkinImageWidth: 1, SkinImageHeight: 1, SkinData: []byte{1, 2, 3, 0}}}
	encode := func(p packet.Packet) []byte {
		t.Helper()
		var b bytes.Buffer
		header := packet.Header{PacketID: p.ID()}
		if err := header.Write(&b); err != nil {
			t.Fatal(err)
		}
		p.Marshal(protocol.NewWriter(&b, 0))
		return b.Bytes()
	}
	mapBytes := encode(mapPacket)
	input := binary.LittleEndian.AppendUint32([]byte("BTCP"), 5)
	input = binary.LittleEndian.AppendUint64(input, 0)
	for _, raw := range [][]byte{mapBytes, mapBytes, append(bytes.Clone(mapBytes), 0), encode(skin)} {
		block := s2.EncodeSnappy(nil, raw)
		input = binary.LittleEndian.AppendUint32(input, 0xaaaaaaaa)
		// #nosec G115 -- synthetic packet blocks are small.
		input = binary.LittleEndian.AppendUint32(input, uint32(len(block)))
		input = append(input, 0)
		input = binary.LittleEndian.AppendUint64(input, 1000)
		input = append(input, block...)
		input = binary.LittleEndian.AppendUint32(input, 0xbbbbbbbb)
	}
	dir := t.TempDir()
	path, root := filepath.Join(dir, "input.btcp"), filepath.Join(dir, "capture")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"--bedrock-version=" + bedrockprofile.BundledProfile().ID, "import", "pcap2", path, root}, &out, &diag); code != 0 || strings.Contains(diag.String(), "incomplete") {
		t.Fatalf("import %d: %s", code, &diag)
	}
	maps := inspectOutput(t, root, 0, "--format", "maps")
	var report struct {
		Observations int               `json:"observations"`
		Rejected     []json.RawMessage `json:"rejected"`
		Limitations  []string          `json:"limitations"`
		Tiles        []struct {
			Sequences []uint64 `json:"sequences"`
			PNG       []byte   `json:"png_base64"`
		} `json:"tiles"`
	}
	if err := json.Unmarshal(maps, &report); err != nil {
		t.Fatal(err)
	}
	if report.Observations != 3 || len(report.Rejected) != 1 || len(report.Tiles) != 2 ||
		len(report.Limitations) == 0 || report.Tiles[0].Sequences[0] != 2 || report.Tiles[1].Sequences[0] != 4 {
		t.Fatalf("map provenance: %s", maps)
	}
	index, err := os.ReadFile(filepath.Join(root, "artifacts", "skins", "index.jsonl"))
	if err != nil || !bytes.Contains(index, []byte(`"source_sequence":8`)) {
		t.Fatalf("skin index %s, %v", index, err)
	}
	var row struct {
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(index), &row); err != nil {
		t.Fatal(err)
	}
	imgFile, err := os.Open(filepath.Join(root, filepath.FromSlash(row.Files["skin"])))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = imgFile.Close() }()
	img, err := png.Decode(imgFile)
	if err != nil || img.At(0, 0) != (color.NRGBA{R: 1, G: 2, B: 3, A: 0}) {
		t.Fatalf("skin image: %v", err)
	}
}
