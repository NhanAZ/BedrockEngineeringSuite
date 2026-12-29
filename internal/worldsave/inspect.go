// Package worldsave inspects explicitly selected Bedrock saves without modifying them.
package worldsave

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/df-mc/goleveldb/leveldb"
	"github.com/df-mc/goleveldb/leveldb/opt"
)

const (
	maxSaveBytes  = 2 << 30
	maxFiles      = 65536
	maxLevelBytes = 16 << 20
	maxRecords    = 2_000_000
)

// Report describes the selected container and its database without exposing record values.
type Report struct {
	Schema         int               `json:"schema"`
	Container      string            `json:"container"`
	Metadata       Metadata          `json:"metadata"`
	Records        uint64            `json:"records"`
	RecordTypes    map[string]uint64 `json:"record_types"`
	UnknownRecords uint64            `json:"unknown_records"`
}

var databaseName = regexp.MustCompile(`^(CURRENT(\.bak)?|MANIFEST-[0-9]+|[0-9]+\.(ldb|sst|log)|LOG(\.old)?|LOCK)$`)
var manifestName = regexp.MustCompile(`^MANIFEST-[0-9]+\n$`)

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

// Inspect reads a world directory or a .mcworld file. Database files are staged
// privately so even database recovery or locking cannot change the source.
func Inspect(ctx context.Context, source string) (report Report, err error) {
	err = withDatabase(ctx, source, func(container string, _ []byte, metadata Metadata, db *leveldb.DB) error {
		report = Report{Schema: 1, Container: container, Metadata: metadata, RecordTypes: make(map[string]uint64)}
		iter := db.NewIterator(nil, nil)
		defer iter.Release()
		for iter.Next() {
			if err := ctx.Err(); err != nil {
				return err
			}
			if report.Records >= maxRecords {
				return fmt.Errorf("database exceeds %d records", maxRecords)
			}
			report.Records++
			if kind := recordType(iter.Key()); kind != "" {
				report.RecordTypes[kind]++
			} else {
				report.UnknownRecords++
			}
		}
		if err := iter.Error(); err != nil {
			return fmt.Errorf("read database: %w", err)
		}
		return nil
	})
	return report, err
}

// withDatabase keeps the source, staged files and database alive only for the callback.
func withDatabase(ctx context.Context, source string, visit func(string, []byte, Metadata, *leveldb.DB) error) (err error) {
	var report Report
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	var sourceFS fs.FS
	if info.IsDir() {
		root, openErr := os.OpenRoot(source)
		if openErr != nil {
			return openErr
		}
		defer func() { err = errors.Join(err, root.Close()) }()
		sourceFS = root.FS()
		report.Container = "directory"
	} else {
		if !info.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(source), ".mcworld") {
			return errors.New("expected a world directory or .mcworld file")
		}
		archive, openErr := zip.OpenReader(source)
		if openErr != nil {
			return openErr
		}
		defer func() { err = errors.Join(err, archive.Close()) }()
		if err := validateArchive(archive.File); err != nil {
			return err
		}
		sourceFS = &archive.Reader
		report.Container = "mcworld"
	}
	level, err := readFile(ctx, sourceFS, "level.dat", maxLevelBytes)
	if err != nil {
		return fmt.Errorf("level.dat: %w", err)
	}
	report.Metadata, err = readMetadata(level)
	if err != nil {
		return fmt.Errorf("level.dat: %w", err)
	}
	stage, err := os.MkdirTemp("", "bedrock-world-inspect-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(stage)) }()
	if err := stageDatabase(ctx, sourceFS, stage); err != nil {
		return err
	}
	db, err := leveldb.OpenFile(stage, &opt.Options{ReadOnly: true, ErrorIfMissing: true, Strict: opt.StrictAll})
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	return visit(report.Container, level, report.Metadata, db)
}

func validateArchive(files []*zip.File) error {
	if len(files) > maxFiles {
		return fmt.Errorf("archive exceeds %d entries", maxFiles)
	}
	seen := make(map[string]bool, len(files))
	var total uint64
	for _, f := range files {
		name := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, `\:`) || strings.IndexFunc(name, func(r rune) bool { return r < 32 || r == 127 }) >= 0 || seen[name] {
			return fmt.Errorf("invalid or duplicate archive path %q", f.Name)
		}
		seen[name] = true
		if !f.Mode().IsRegular() && !f.Mode().IsDir() {
			return fmt.Errorf("non-regular archive entry %q", f.Name)
		}
		if f.UncompressedSize64 > maxSaveBytes-total {
			return errors.New("archive exceeds uncompressed size limit")
		}
		total += f.UncompressedSize64
	}
	return nil
}

func readFile(ctx context.Context, source fs.FS, name string, limit int64) ([]byte, error) {
	// Check the directory entry itself so symlinks are never followed.
	dir, base := path.Split(name)
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(source, dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Name() == base && !entry.Type().IsRegular() {
			return nil, errors.New("expected a regular file")
		}
	}
	f, err := source.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(contextReader{ctx, f}, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("file exceeds size limit")
	}
	return b, nil
}

func stageDatabase(ctx context.Context, source fs.FS, stage string) error {
	root, err := fs.ReadDir(source, ".")
	if err != nil {
		return err
	}
	for _, e := range root {
		if e.Name() == "db" && !e.IsDir() {
			return errors.New("db must be a directory")
		}
	}
	files, err := fs.ReadDir(source, "db")
	if err != nil {
		return fmt.Errorf("database directory: %w", err)
	}
	if len(files) > maxFiles {
		return fmt.Errorf("database exceeds %d files", maxFiles)
	}
	var total int64
	for _, entry := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		if !entry.Type().IsRegular() || !databaseName.MatchString(name) {
			return fmt.Errorf("invalid database entry %q", name)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if name == "CURRENT" && info.Size() > 128 {
			return errors.New("database CURRENT exceeds size limit")
		}
		if info.Size() < 0 || info.Size() > maxSaveBytes-total {
			return errors.New("database exceeds size limit")
		}
		total += info.Size()
		if name == "LOCK" || name == "CURRENT.bak" || strings.HasPrefix(name, "LOG") {
			continue
		}
		if err := copyDatabaseFile(ctx, source, name, filepath.Join(stage, name), info.Size()); err != nil {
			return err
		}
	}
	current, err := os.ReadFile(filepath.Join(stage, "CURRENT"))
	if err != nil {
		return fmt.Errorf("database CURRENT: %w", err)
	}
	if !manifestName.Match(current) {
		return errors.New("invalid database CURRENT")
	}
	if _, err := os.Stat(filepath.Join(stage, strings.TrimSuffix(string(current), "\n"))); err != nil { // #nosec G703 -- CURRENT is restricted to a manifest basename above.
		return fmt.Errorf("database manifest: %w", err)
	}
	return nil
}

func copyDatabaseFile(ctx context.Context, source fs.FS, name, dest string, size int64) error {
	in, err := source.Open("db/" + name)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(contextReader{ctx, in}, size+1))
	closeErr := out.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("database file %q changed size", name)
	}
	return nil
}
