package worldsave

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/df-mc/goleveldb/leveldb"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func updateRecords(t *testing.T, dir string, entries map[string][]byte) {
	t.Helper()
	db, err := leveldb.OpenFile(filepath.Join(dir, "db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range entries {
		if err := db.Put([]byte(key), value, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestReadPreservesRecordsAndSource(t *testing.T) {
	dir := makeWorld(t)
	chunk := make([]byte, 12)
	binary.LittleEndian.PutUint32(chunk, 0xfffffff8)
	binary.LittleEndian.PutUint32(chunk[4:], 7)
	binary.LittleEndian.PutUint32(chunk[8:], 2)
	key := append(bytes.Clone(chunk), '/', 0xfc)
	updateRecords(t, dir, map[string][]byte{
		string(append(make([]byte, 8), ',')):    {42},
		string(append(make([]byte, 8), '/', 0)): {9, 0, 0},
		string(key):                             {9, 0, 0xfc},
		"unknown-key":                           {0, 255, 1},
	})
	before := treeDigest(t, dir)
	var source Source
	var records []Record
	report, err := Read(context.Background(), dir, func(s Source) error { source = s; return nil }, func(r Record) error { records = append(records, r); return nil })
	if err != nil || report.Status != "complete" || report.Records != 6 || source.ID != report.SourceID || len(source.LevelDat) == 0 {
		t.Fatalf("read: %+v %v", report, err)
	}
	var unknown, addressed bool
	for _, r := range records {
		if r.SourceID != source.ID {
			t.Fatal("missing source provenance")
		}
		if string(r.Key) == "unknown-key" {
			unknown = r.Type == "unknown" && bytes.Equal(r.Value, []byte{0, 255, 1})
		}
		if bytes.Equal(r.Key, key) {
			addressed = r.Address != nil && r.Address.X == -8 && r.Address.Z == 7 && r.Address.Dimension == 2 && r.Address.SectionY != nil && *r.Address.SectionY == -4
		}
	}
	if !unknown || !addressed || before != treeDigest(t, dir) {
		t.Fatal("record, address or source changed")
	}
	archive := worldArchive(t, dir)
	other, err := Read(context.Background(), archive, nil, nil)
	if err != nil || other.SourceID != report.SourceID {
		t.Fatalf("logical identity differs: %+v %v", other, err)
	}
	stop := errors.New("stop")
	_, err = Read(context.Background(), dir, nil, func(Record) error { return stop })
	if !errors.Is(err, stop) {
		t.Fatalf("callback error: %v", err)
	}
}

func TestReadRejectsUnsupportedVersionsBeforeCallbacks(t *testing.T) {
	dir := makeWorld(t)
	updateRecords(t, dir, map[string][]byte{string(append(make([]byte, 8), ',')): {41}, string(append(make([]byte, 8), '/', 0)): {7, 0}})
	called := false
	report, err := Read(context.Background(), dir, func(Source) error { called = true; return nil }, nil)
	if !errors.Is(err, ErrUnsupported) || report.Status != "unsupported" || len(report.Issues) != 2 || called {
		t.Fatalf("versions: %+v %v", report, err)
	}
	level := filepath.Join(dir, "level.dat")
	b, err := os.ReadFile(level)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(b, 11)
	if err := os.WriteFile(level, b, 0600); err != nil { // #nosec G703 -- Path is inside the test-created fixture.
		t.Fatal(err)
	}
	report, err = Read(context.Background(), dir, nil, nil)
	if !errors.Is(err, ErrUnsupported) || len(report.Issues) != 1 || report.Issues[0].Reason != "unsupported_header_version" {
		t.Fatalf("header: %+v %v", report, err)
	}
	raw, err := nbt.MarshalEncoding(struct{ StorageVersion int32 }{8}, nbt.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	header := binary.LittleEndian.AppendUint32(nil, 10)
	header = binary.LittleEndian.AppendUint32(header, uint32(len(raw))) // #nosec G115 -- Synthetic fixture.
	if err := os.WriteFile(level, append(header, raw...), 0600); err != nil {
		t.Fatal(err)
	}
	updateRecords(t, dir, map[string][]byte{string(append(make([]byte, 8), ',')): {42}, string(append(make([]byte, 8), '/', 0)): {9, 0, 0}})
	report, err = Read(context.Background(), dir, nil, nil)
	if !errors.Is(err, ErrUnsupported) || len(report.Issues) != 1 || report.Issues[0].Reason != "unsupported_storage_version" {
		t.Fatalf("storage: %+v %v", report, err)
	}
}
