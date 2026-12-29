package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/buildinfo"
	"github.com/klauspost/compress/s2"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func btcpViewFixture(records ...[]byte) []byte {
	input := binary.LittleEndian.AppendUint32([]byte("BTCP"), 5)
	input = binary.LittleEndian.AppendUint64(input, 0)
	for _, raw := range records {
		block := s2.EncodeSnappy(nil, raw)
		input = binary.LittleEndian.AppendUint32(input, 0xaaaaaaaa)
		// #nosec G115 -- synthetic packet blocks are small.
		input = binary.LittleEndian.AppendUint32(input, uint32(len(block)))
		input = append(input, 0)
		input = binary.LittleEndian.AppendUint64(input, 1000)
		input = append(input, block...)
		input = binary.LittleEndian.AppendUint32(input, 0xbbbbbbbb)
	}
	return input
}

func TestImportedBTCPWorldView(t *testing.T) {
	oldCommit := buildinfo.Commit
	buildinfo.Commit = strings.Repeat("a", 40)
	t.Cleanup(func() { buildinfo.Commit = oldCommit })
	encode := func(p packet.Packet) []byte {
		t.Helper()
		var b bytes.Buffer
		h := packet.Header{PacketID: p.ID()}
		if err := h.Write(&b); err != nil {
			t.Fatal(err)
		}
		p.Marshal(protocol.NewWriter(&b, 0))
		return b.Bytes()
	}
	start := encode(&packet.StartGame{PropertyData: map[string]any{}})
	chunk := encode(&packet.LevelChunk{Dimension: 0, SubChunkCount: 1, RawPayload: []byte{9, 1, 0, 1, 6, 88, 88}})
	update := encode(&packet.UpdateBlock{Position: protocol.BlockPos{1, 2, 3}, NewBlockRuntimeID: 99})
	input := btcpViewFixture(start, chunk, update, append(bytes.Clone(update), 0))
	dir := t.TempDir()
	path, root := filepath.Join(dir, "input.btcp"), filepath.Join(dir, "capture")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"--bedrock-version=" + bedrockprofile.BundledProfile().ID, "import", "pcap2", path, root}, &out, &diag); code != 0 {
		t.Fatalf("import %d: %s", code, &diag)
	}
	report := inspectOutput(t, root, 0, "--format", "world")
	rows := bytes.Split(bytes.TrimSpace(report), []byte{'\n'})
	var summary struct {
		Profile  string            `json:"profile_override"`
		Sections int               `json:"sections"`
		Issues   []json.RawMessage `json:"issues"`
		Limits   []string          `json:"limitations"`
	}
	if err := json.Unmarshal(rows[0], &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Profile == "" || summary.Sections == 0 || len(summary.Issues) == 0 || len(summary.Limits) == 0 ||
		!bytes.Contains(report, []byte(`99,6`)) || !bytes.Contains(report, []byte(`"sequence":8`)) {
		t.Fatalf("world provenance or diagnostics: %s", report)
	}

	// A save needs an observed StartGame, a matching palette and a single flow.
	start = encode(&packet.StartGame{PropertyData: map[string]any{}, UseBlockNetworkIDHashes: true})
	update = encode(&packet.UpdateBlock{Position: protocol.BlockPos{1, 2, 3}, NewBlockRuntimeID: 2150698529})
	if err := os.WriteFile(path, btcpViewFixture(start, update), 0o600); err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(dir, "save-capture")
	out.Reset()
	diag.Reset()
	if code := run([]string{"--bedrock-version=" + bedrockprofile.BundledProfile().ID, "import", "pcap2", path, root}, &out, &diag); code != 0 {
		t.Fatalf("import %d: %s", code, &diag)
	}
	var palette bytes.Buffer
	for _, name := range []string{"minecraft:air", "minecraft:stone"} {
		if err := nbt.NewEncoder(&palette).Encode(map[string]any{"name": name, "states": map[string]any{}, "version": int32(18168865)}); err != nil {
			t.Fatal(err)
		}
	}
	palettePath := filepath.Join(dir, "states.nbt")
	if err := os.WriteFile(palettePath, palette.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	world := inspectOutput(t, root, 0, "--format", "mcworld", "--block-palette", palettePath)
	archive, err := zip.NewReader(bytes.NewReader(world), int64(len(world)))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, file := range archive.File {
		if file.Name == "bedrock-engineering-suite.json" {
			reader, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			var metadata map[string]any
			err = json.NewDecoder(reader).Decode(&metadata)
			if closeErr := reader.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if err != nil {
				t.Fatal(err)
			}
			sources, ok := metadata["sources"].([]any)
			if !ok || len(sources) != 1 {
				t.Fatalf("save sources: %v", metadata)
			}
			source, ok := sources[0].(map[string]any)
			if !ok || source["profile_override"] != bedrockprofile.BundledProfile().ID {
				t.Fatalf("save provenance: %v", metadata)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("missing save provenance")
	}
}
