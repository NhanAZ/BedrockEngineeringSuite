package worldsave

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf8"
)

// Metadata contains a projection of named level.dat fields. Missing fields are omitted.
type Metadata struct {
	HeaderVersion uint32         `json:"header_version"`
	Fields        map[string]any `json:"fields"`
}

type headerVersionError struct{ version uint32 }

func (e *headerVersionError) Error() string {
	return fmt.Sprintf("unsupported header version %d", e.version)
}

// diskTags validates the complete little-endian NBT tree while extracting only
// selected root fields. Lengths are checked before slicing or allocating.
type diskTags struct {
	data       []byte
	pos, nodes int
}

func (d *diskTags) take(n int) ([]byte, error) {
	if n < 0 || n > len(d.data)-d.pos {
		return nil, errors.New("truncated NBT")
	}
	b := d.data[d.pos : d.pos+n]
	d.pos += n
	return b, nil
}

func (d *diskTags) text() (string, error) {
	b, err := d.take(2)
	if err != nil {
		return "", err
	}
	b, err = d.take(int(binary.LittleEndian.Uint16(b)))
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) {
		return "", errors.New("invalid NBT string")
	}
	return string(b), nil
}

func (d *diskTags) count() (int, error) {
	b, err := d.take(4)
	if err != nil {
		return 0, err
	}
	n := binary.LittleEndian.Uint32(b)
	if n > 1<<20 {
		return 0, errors.New("NBT collection exceeds limit")
	}
	return int(n), nil
}

func (d *diskTags) value(tag byte, depth int) error {
	d.nodes++
	if depth > 32 || d.nodes > 1<<20 {
		return errors.New("NBT complexity exceeds limit")
	}
	width := map[byte]int{1: 1, 2: 2, 3: 4, 4: 8, 5: 4, 6: 8}[tag]
	if width != 0 {
		_, err := d.take(width)
		return err
	}
	switch tag {
	case 7, 11, 12:
		n, err := d.count()
		if err != nil {
			return err
		}
		width = map[byte]int{7: 1, 11: 4, 12: 8}[tag]
		_, err = d.take(n * width)
		return err
	case 8:
		_, err := d.text()
		return err
	case 9:
		b, err := d.take(1)
		if err != nil {
			return err
		}
		kind := b[0]
		n, err := d.count()
		if err != nil {
			return err
		}
		if kind > 12 || (kind == 0 && n != 0) {
			return errors.New("invalid NBT list type")
		}
		for range n {
			if err := d.value(kind, depth+1); err != nil {
				return err
			}
		}
		return nil
	case 10:
		for {
			b, err := d.take(1)
			if err != nil {
				return err
			}
			if b[0] == 0 {
				return nil
			}
			if _, err := d.text(); err != nil {
				return err
			}
			if err := d.value(b[0], depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("invalid NBT tag %d", tag)
	}
}

func readMetadata(data []byte) (Metadata, error) {
	m := Metadata{Fields: make(map[string]any)}
	if len(data) < 8 {
		return m, errors.New("truncated header")
	}
	m.HeaderVersion = binary.LittleEndian.Uint32(data[:4])
	if m.HeaderVersion != 10 {
		return m, &headerVersionError{version: m.HeaderVersion}
	}
	if int64(binary.LittleEndian.Uint32(data[4:8])) != int64(len(data)-8) {
		return m, errors.New("payload length does not match header")
	}
	d := diskTags{data: data[8:]}
	b, err := d.take(1)
	if err != nil || b[0] != 10 {
		return m, errors.New("expected root NBT compound")
	}
	if _, err := d.text(); err != nil {
		return m, err
	}
	for {
		b, err = d.take(1)
		if err != nil {
			return m, err
		}
		tag := b[0]
		if tag == 0 {
			break
		}
		name, err := d.text()
		if err != nil {
			return m, err
		}
		start := d.pos
		if err := d.value(tag, 1); err != nil {
			return m, err
		}
		if name == "LevelName" && tag == 8 {
			v := diskTags{data: d.data[start:d.pos]}
			m.Fields[name], _ = v.text()
		}
		if tag == 3 {
			switch name {
			case "StorageVersion", "NetworkVersion", "WorldVersion", "GameType", "Generator", "SpawnX", "SpawnY", "SpawnZ":
				m.Fields[name] = int32(binary.LittleEndian.Uint32(d.data[start:d.pos])) // #nosec G115 -- Preserve signed NBT bits.
			}
		}
	}
	if d.pos != len(d.data) {
		return m, errors.New("trailing NBT data")
	}
	return m, nil
}
