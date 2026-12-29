package worldsave

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"

	"github.com/df-mc/goleveldb/leveldb"
)

// ErrUnsupported indicates a valid container whose version cannot be imported.
var ErrUnsupported = errors.New("unsupported world version")

// Source identifies the logical save by its level.dat and ordered database records.
// LevelDat and record bytes are private source data.
type Source struct {
	ID        string   `json:"id"`
	Container string   `json:"container"`
	Metadata  Metadata `json:"metadata"`
	LevelDat  []byte   `json:"level_dat"`
}

// Record preserves the exact key and value, including unrecognised records.
type Record struct {
	SourceID string   `json:"source_id"`
	Type     string   `json:"type"`
	Key      []byte   `json:"key"`
	Value    []byte   `json:"value"`
	Address  *Address `json:"address,omitempty"`
}

// CompatibilityIssue contains no raw database keys or values.
type CompatibilityIssue struct {
	Reason    string `json:"reason"`
	KeySHA256 string `json:"key_sha256,omitempty"`
	Version   *int64 `json:"version,omitempty"`
}

// ReadReport describes compatibility and the number of omitted issue details.
type ReadReport struct {
	Schema        int                  `json:"schema"`
	Status        string               `json:"status"`
	SourceID      string               `json:"source_id,omitempty"`
	Records       uint64               `json:"records"`
	Issues        []CompatibilityIssue `json:"issues"`
	OmittedIssues uint64               `json:"omitted_issues"`
}

func (r *ReadReport) issue(reason string, key []byte, version *int64) {
	if len(r.Issues) >= 256 {
		r.OmittedIssues++
		return
	}
	i := CompatibilityIssue{Reason: reason, Version: version}
	if key != nil {
		sum := sha256.Sum256(key)
		i.KeySHA256 = hex.EncodeToString(sum[:])
	}
	r.Issues = append(r.Issues, i)
}

// Read validates versions before delivering a source and its records. Callbacks
// receive owned bytes and may retain them. A failed callback stops the read.
func Read(ctx context.Context, source string, begin func(Source) error, visit func(Record) error) (report ReadReport, err error) {
	report = ReadReport{Schema: 1, Status: "reading", Issues: []CompatibilityIssue{}}
	err = withDatabase(ctx, source, func(container string, level []byte, metadata Metadata, db *leveldb.DB) error {
		storage, ok := metadata.Fields["StorageVersion"].(int32)
		if !ok {
			report.issue("missing_storage_version", nil, nil)
		} else if storage != 9 {
			v := int64(storage)
			report.issue("unsupported_storage_version", nil, &v)
		}
		h := sha256.New()
		_, _ = h.Write([]byte("bedrock-world-records-v1"))
		hashPart(h, level)
		err := walkRecords(ctx, db, func(key, value []byte) error {
			report.Records++
			hashPart(h, key)
			hashPart(h, value)
			switch recordType(key) {
			case "chunk_version":
				if len(value) != 1 {
					report.issue("invalid_chunk_version_record", key, nil)
				} else if value[0] != 42 {
					v := int64(value[0])
					report.issue("unsupported_chunk_version", key, &v)
				}
			case "subchunk":
				if len(value) < 2 || (value[0] == 9 && len(value) < 3) {
					report.issue("invalid_subchunk_header", key, nil)
				} else if value[0] != 8 && value[0] != 9 {
					v := int64(value[0])
					report.issue("unsupported_subchunk_version", key, &v)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		report.SourceID = hex.EncodeToString(h.Sum(nil))
		if len(report.Issues) > 0 || report.OmittedIssues > 0 {
			report.Status = "unsupported"
			return ErrUnsupported
		}
		s := Source{ID: report.SourceID, Container: container, Metadata: metadata, LevelDat: bytes.Clone(level)}
		if begin != nil {
			if err := begin(s); err != nil {
				return err
			}
		}
		if visit != nil {
			if err := walkRecords(ctx, db, func(key, value []byte) error {
				kind := recordType(key)
				if kind == "" {
					kind = "unknown"
				}
				return visit(Record{SourceID: s.ID, Type: kind, Key: bytes.Clone(key), Value: bytes.Clone(value), Address: recordAddress(kind, key)})
			}); err != nil {
				return err
			}
		}
		report.Status = "complete"
		return nil
	})
	var header *headerVersionError
	if errors.As(err, &header) {
		v := int64(header.version)
		report.issue("unsupported_header_version", nil, &v)
		report.Status = "unsupported"
		err = errors.Join(ErrUnsupported, err)
	}
	return report, err
}

func hashPart(h hash.Hash, b []byte) {
	var size [8]byte
	binary.LittleEndian.PutUint64(size[:], uint64(len(b)))
	_, _ = h.Write(size[:])
	_, _ = h.Write(b)
}

func walkRecords(ctx context.Context, db *leveldb.DB, visit func([]byte, []byte) error) error {
	iter := db.NewIterator(nil, nil)
	defer iter.Release()
	var count, size int64
	for iter.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		count++
		key, value := iter.Key(), iter.Value()
		if count > maxRecords || len(key) > 1<<20 || len(value) > 64<<20 {
			return errors.New("database record limit exceeded")
		}
		size += int64(len(key)) + int64(len(value))
		if size > maxSaveBytes {
			return errors.New("database logical size limit exceeded")
		}
		if err := visit(key, value); err != nil {
			return err
		}
	}
	if err := iter.Error(); err != nil {
		return fmt.Errorf("read database: %w", err)
	}
	return nil
}
