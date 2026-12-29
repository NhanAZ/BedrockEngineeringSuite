package worldsave

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/df-mc/goleveldb/leveldb"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func makeWorld(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	raw, err := nbt.MarshalEncoding(struct {
		LevelName                              string
		StorageVersion, NetworkVersion, SpawnX int32
		Extra                                  []int32
	}{"Synthetic", 9, 2259, -32, []int32{1, 2}}, nbt.LittleEndian)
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
	for _, key := range [][]byte{append(make([]byte, 8), ','), append(make([]byte, 8), '/', 0), append(make([]byte, 12), '+'), []byte("~local_player"), []byte("unknown-key")} {
		if err := db.Put(key, []byte{1, 2, 3}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return dir
}

func treeDigest(t *testing.T, dir string) [32]byte {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil {
			return err
		}
		_, _ = io.WriteString(h, filepath.ToSlash(rel)+"\x00")
		if !entry.IsDir() {
			b, err := os.ReadFile(name) // #nosec G122 -- Walking a test-created private fixture.
			if err != nil {
				return err
			}
			_, _ = h.Write(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

func worldArchive(t *testing.T, dir string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "world.mcworld")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		w, err := z.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(file) // #nosec G122 -- Walking a test-created private fixture.
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestInspectDirectoryAndArchiveAreReadOnly(t *testing.T) {
	dir := makeWorld(t)
	archive := worldArchive(t, dir)
	before := treeDigest(t, dir)
	archiveBefore, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Inspect(context.Background(), archive)
	if err != nil {
		t.Fatal(err)
	}
	if a.Container != "directory" || b.Container != "mcworld" {
		t.Fatalf("containers: %s %s", a.Container, b.Container)
	}
	a.Container, b.Container = "", ""
	if !reflect.DeepEqual(a, b) || a.Records != 5 || a.UnknownRecords != 1 || a.RecordTypes["subchunk"] != 1 || a.Metadata.Fields["SpawnX"] != int32(-32) {
		t.Fatalf("reports: %+v %+v", a, b)
	}
	archiveAfter, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if before != treeDigest(t, dir) || !bytes.Equal(archiveBefore, archiveAfter) {
		t.Fatal("source modified")
	}
}

func TestRejectInvalidArchivePaths(t *testing.T) {
	for _, names := range [][]string{{"../level.dat"}, {"/level.dat"}, {`db\CURRENT`}, {"C:/level.dat"}, {"db/../level.dat"}, {"level.dat", "level.dat"}, {"db/./CURRENT"}} {
		var data bytes.Buffer
		z := zip.NewWriter(&data)
		for _, name := range names {
			if _, err := z.Create(name); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		r, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
		if err != nil {
			t.Fatal(err)
		}
		if err := validateArchive(r.File); err == nil {
			t.Errorf("accepted %q", names)
		}
	}
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	h := &zip.FileHeader{Name: "db/CURRENT"}
	h.SetMode(os.ModeSymlink | 0777)
	if _, err := z.CreateHeader(h); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateArchive(r.File); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestRejectMalformedMetadataAndDatabase(t *testing.T) {
	for _, data := range [][]byte{nil, {10, 0, 0, 0, 1, 0, 0, 0}, {9, 0, 0, 0, 0, 0, 0, 0}, {10, 0, 0, 0, 4, 0, 0, 0, 10, 0, 0, 1}} {
		if _, err := readMetadata(data); err == nil {
			t.Errorf("accepted %v", data)
		}
	}
	// A forged list count must be rejected without allocating from that count.
	bad := []byte{10, 0, 0, 0, 12, 0, 0, 0, 10, 0, 0, 9, 0, 0, 3, 255, 255, 255, 127, 0}
	if _, err := readMetadata(bad); err == nil {
		t.Fatal("accepted oversized list")
	}
	dir := makeWorld(t)
	current := filepath.Join(dir, "db", "CURRENT")
	if err := os.WriteFile(current, []byte("../outside\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), dir); err == nil || !strings.Contains(err.Error(), "CURRENT") {
		t.Fatalf("invalid CURRENT: %v", err)
	}
	dir = makeWorld(t)
	if err := os.WriteFile(filepath.Join(dir, "db", "CURRENT"), []byte("MANIFEST-999999\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), dir); err == nil {
		t.Fatal("accepted missing manifest")
	}
	dir = makeWorld(t)
	currentBytes, err := os.ReadFile(filepath.Join(dir, "db", "CURRENT"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := strings.TrimSuffix(string(currentBytes), "\n")
	if !manifestName.Match(currentBytes) {
		t.Fatal("invalid synthetic CURRENT")
	}
	if err := os.WriteFile(filepath.Join(dir, "db", manifest), []byte{255, 255, 255}, 0600); err != nil {
		t.Fatal(err)
	} // #nosec G703 -- Validated synthetic manifest basename.
	if _, err := Inspect(context.Background(), dir); err == nil {
		t.Fatal("accepted corrupt manifest")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Inspect(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}
