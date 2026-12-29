package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/df-mc/goleveldb/leveldb"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func TestInspectWorldSave(t *testing.T) {
	dir := t.TempDir()
	raw, err := nbt.MarshalEncoding(struct {
		LevelName      string
		StorageVersion int32
	}{"Test", 9}, nbt.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	header := binary.LittleEndian.AppendUint32(nil, 10)
	header = binary.LittleEndian.AppendUint32(header, uint32(len(raw))) // #nosec G115 -- Synthetic fixture.
	if err := os.WriteFile(filepath.Join(dir, "level.dat"), append(header, raw...), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := leveldb.OpenFile(filepath.Join(dir, "db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	var output, diagnostics bytes.Buffer
	if code := run([]string{"inspect", "--format", "world-save", dir}, &output, &diagnostics); code != 0 {
		t.Fatalf("exit %d: %s", code, diagnostics.String())
	}
	var report struct {
		Container string `json:"container"`
		Metadata  struct {
			Fields map[string]any `json:"fields"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(output.Bytes(), &report); err != nil || report.Container != "directory" || report.Metadata.Fields["LevelName"] != "Test" {
		t.Fatalf("report %s: %v", output.String(), err)
	}
	output.Reset()
	diagnostics.Reset()
	if code := run([]string{"inspect", "--format", "world-save", "--kind", "packet.raw", dir}, &output, &diagnostics); code != 2 {
		t.Fatalf("filter exit %d: %s", code, diagnostics.String())
	}
	output.Reset()
	diagnostics.Reset()
	if code := run([]string{"inspect", "--format", "world-records", dir}, &output, &diagnostics); code != 0 {
		t.Fatalf("records exit %d: %s", code, diagnostics.String())
	}
	dec := json.NewDecoder(&output)
	for _, want := range []string{"world.source", "world.read_report"} {
		var row struct {
			Kind string `json:"kind"`
		}
		if err := dec.Decode(&row); err != nil || row.Kind != want {
			t.Fatalf("want %s, got %+v: %v", want, row, err)
		}
	}
	output.Reset()
	diagnostics.Reset()
	if code := run([]string{"inspect", "--format", "world-blocks", dir}, &output, &diagnostics); code != 0 {
		t.Fatalf("blocks exit %d: %s", code, diagnostics.String())
	}
	var row struct {
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(&output).Decode(&row); err != nil || row.Kind != "world.block_report" {
		t.Fatalf("blocks report %+v: %v", row, err)
	}
	output.Reset()
	diagnostics.Reset()
	if code := run([]string{"inspect", "--format", "world-actors", dir}, &output, &diagnostics); code != 0 {
		t.Fatalf("actors exit %d: %s", code, diagnostics.String())
	}
	if err := json.NewDecoder(&output).Decode(&row); err != nil || row.Kind != "world.actor_report" {
		t.Fatalf("actors report %+v: %v", row, err)
	}
	output.Reset()
	diagnostics.Reset()
	args := []string{"inspect", "--format", "world-merge", "--precedence", "last", "--merge-offset", "0,0,0", "--merge-offset", "1,0,-1", dir, dir}
	if code := run(args, &output, &diagnostics); code != 0 {
		t.Fatalf("merge exit %d: %s", code, diagnostics.String())
	}
	if err := json.NewDecoder(&output).Decode(&row); err != nil || row.Kind != "world.merge_report" {
		t.Fatalf("merge report %+v: %v", row, err)
	}
	output.Reset()
	diagnostics.Reset()
	if code := run([]string{"inspect", "--format", "world-merge", "--precedence", "last", dir, dir}, &output, &diagnostics); code != 2 {
		t.Fatalf("missing offsets exit %d: %s", code, diagnostics.String())
	}
}
