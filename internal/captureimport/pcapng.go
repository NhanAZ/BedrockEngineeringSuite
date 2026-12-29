package captureimport

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"time"
)

// Blocks include headers, padding, options and the trailing length.
const maxPCAPNGBlock = maxRecord + 65536
const maxPCAPNGInterfaces = 65536

type ngInterface struct {
	link           uint32
	snap           uint32
	base, exponent uint8
	offset         int64
}

// ngOptions validates option boundaries even for options we do not interpret.
// The original file retains all options, including unknown vendor options.
func ngOptions(data []byte, order binary.ByteOrder, visit func(uint16, []byte) error) error {
	for len(data) != 0 {
		if len(data) < 4 {
			return errors.New("short option header")
		}
		code, size := order.Uint16(data[:2]), int(order.Uint16(data[2:4]))
		padded := (size + 3) &^ 3
		if padded > len(data)-4 {
			return errors.New("option exceeds block")
		}
		if code == 0 {
			if size != 0 || len(data) != 4 {
				return errors.New("invalid end of options")
			}
			return nil
		}
		if visit != nil {
			if err := visit(code, data[4:4+size]); err != nil {
				return err
			}
		}
		data = data[4+padded:]
	}
	return nil
}

func ngReadInterface(data []byte, order binary.ByteOrder) (ngInterface, error) {
	var iface ngInterface
	if len(data) < 8 {
		return iface, errors.New("short interface description")
	}
	iface = ngInterface{link: uint32(order.Uint16(data[:2])), snap: order.Uint32(data[4:8]), base: 10, exponent: 6}
	var resolution, offset bool
	err := ngOptions(data[8:], order, func(code uint16, value []byte) error {
		switch code {
		case 9:
			if resolution || len(value) != 1 {
				return errors.New("invalid interface timestamp resolution")
			}
			resolution = true
			iface.exponent = value[0] & 0x7f
			if value[0]&0x80 != 0 {
				iface.base = 2
			}
		case 14:
			if offset || len(value) != 8 {
				return errors.New("invalid interface timestamp offset")
			}
			offset = true
			// The wire value is a signed two's-complement 64-bit integer.
			// #nosec G115 -- conversion preserves the signed wire bit pattern.
			iface.offset = int64(order.Uint64(value))
		}
		return nil
	})
	return iface, err
}

// ngTime floors the source instant to the recorder's nanosecond clock. The
// original ticks, resolution and offset remain exact in the frame metadata.
func ngTime(stamp FrameTimestamp) (time.Time, error) {
	ticks := new(big.Int).SetUint64(stamp.Ticks)
	denom := new(big.Int).Exp(big.NewInt(int64(stamp.Base)), big.NewInt(int64(stamp.Exponent)), nil)
	nanos := new(big.Int).Mul(ticks, big.NewInt(1000000000))
	nanos.Quo(nanos, denom)
	offset := new(big.Int).Mul(big.NewInt(stamp.OffsetSeconds), big.NewInt(1000000000))
	nanos.Add(nanos, offset)
	if !nanos.IsInt64() {
		return time.Time{}, errors.New("PCAPNG timestamp outside recorder nanosecond range")
	}
	return time.Unix(0, nanos.Int64()).UTC(), nil
}

// readPCAPNG accepts section, interface, enhanced, simple and legacy packet
// blocks. Other block types remain in the preserved source file.
func readPCAPNG(input io.Reader, meta *source, visit visitor) error {
	var order binary.ByteOrder
	var interfaces []ngInterface
	var offset, remaining uint64
	var section uint32
	var bounded, haveSection bool
	var record uint64
	for {
		var head [12]byte
		if _, err := io.ReadFull(input, head[:8]); err != nil {
			if errors.Is(err, io.EOF) {
				if bounded && remaining != 0 {
					return errors.New("PCAPNG section ended before declared length")
				}
				return nil
			}
			return fmt.Errorf("PCAPNG block header at %d: %w", offset, err)
		}
		isSection := string(head[:4]) == "\x0a\x0d\x0d\x0a"
		prefix := 8
		if isSection {
			if bounded && remaining != 0 {
				return errors.New("PCAPNG section ended before declared length")
			}
			if _, err := io.ReadFull(input, head[8:12]); err != nil {
				return fmt.Errorf("PCAPNG byte-order magic at %d: %w", offset, err)
			}
			prefix = 12
			var name string
			switch string(head[8:12]) {
			case "\x4d\x3c\x2b\x1a":
				order, name = binary.LittleEndian, "little"
			case "\x1a\x2b\x3c\x4d":
				order, name = binary.BigEndian, "big"
			default:
				return errors.New("invalid PCAPNG byte-order magic")
			}
			if meta.byteOrder == "" {
				meta.byteOrder = name
			} else if meta.byteOrder != name {
				meta.byteOrder = "mixed"
			}
		} else if !haveSection {
			return errors.New("PCAPNG must begin with a section header")
		}
		size := order.Uint32(head[4:8])
		if size < 12 || size%4 != 0 || size > maxPCAPNGBlock || (isSection && size < 28) {
			return fmt.Errorf("invalid PCAPNG block length %d at %d", size, offset)
		}
		if !isSection && bounded {
			if uint64(size) > remaining {
				return errors.New("PCAPNG block exceeds declared section length")
			}
			remaining -= uint64(size)
		}
		block := make([]byte, size)
		copy(block, head[:prefix])
		if _, err := io.ReadFull(input, block[prefix:]); err != nil {
			return fmt.Errorf("PCAPNG block at %d: %w", offset, err)
		}
		if order.Uint32(block[len(block)-4:]) != size {
			return fmt.Errorf("PCAPNG block length trailer mismatch at %d", offset)
		}
		kind := order.Uint32(block[:4])
		body := block[8 : len(block)-4]
		switch {
		case isSection:
			if order.Uint16(body[4:6]) != 1 || order.Uint16(body[6:8]) != 0 {
				return errors.New("unsupported PCAPNG section version")
			}
			length := order.Uint64(body[8:16])
			bounded = length != math.MaxUint64
			if bounded && (length > math.MaxInt64 || length%4 != 0) {
				return errors.New("invalid PCAPNG section length")
			}
			remaining = length
			if err := ngOptions(body[16:], order, nil); err != nil {
				return fmt.Errorf("PCAPNG section options: %w", err)
			}
			if haveSection {
				section++
			}
			haveSection = true
			interfaces = nil
			meta.version, meta.versionText = 1, "1.0"
		case kind == 1:
			if len(interfaces) >= maxPCAPNGInterfaces {
				return errors.New("PCAPNG section exceeds 65536 interfaces")
			}
			iface, err := ngReadInterface(body, order)
			if err != nil {
				return fmt.Errorf("PCAPNG interface at %d: %w", offset, err)
			}
			interfaces = append(interfaces, iface)
		case kind == 2 || kind == 3 || kind == 6:
			record++
			frame, err := ngPacket(body, order, kind, section, interfaces, record, offset)
			if err != nil {
				return fmt.Errorf("PCAPNG packet at %d: %w", offset, err)
			}
			var instant time.Time
			if frame.Timestamp != nil {
				instant, err = ngTime(*frame.Timestamp)
				if err != nil {
					return fmt.Errorf("PCAPNG packet at %d: %w", offset, err)
				}
			}
			if err := visit(observation{time: instant, bytes: frame.Bytes, frame: &frame}); err != nil {
				return fmt.Errorf("PCAPNG packet %d: %w", record, err)
			}
		}
		offset += uint64(size)
	}
}

func ngPacket(body []byte, order binary.ByteOrder, kind, section uint32, interfaces []ngInterface, record, offset uint64) (FrameRecord, error) {
	var empty FrameRecord
	var id, captured, original uint32
	var stamp *FrameTimestamp
	var drops *uint16
	dataStart := 20
	if kind == 3 {
		if len(body) < 4 {
			return empty, errors.New("short simple packet")
		}
		original = order.Uint32(body[:4])
		dataStart = 4
	} else {
		if len(body) < 20 {
			return empty, errors.New("short packet header")
		}
		if kind == 2 {
			id = uint32(order.Uint16(body[:2]))
			count := order.Uint16(body[2:4])
			drops = &count
		} else {
			id = order.Uint32(body[:4])
		}
		captured, original = order.Uint32(body[12:16]), order.Uint32(body[16:20])
	}
	if uint64(id) >= uint64(len(interfaces)) {
		return empty, errors.New("unknown interface in section")
	}
	iface := interfaces[id]
	if kind == 3 {
		captured = original
		if iface.snap != 0 && captured > iface.snap {
			captured = iface.snap
		}
	} else {
		stamp = &FrameTimestamp{Ticks: uint64(order.Uint32(body[4:8]))<<32 | uint64(order.Uint32(body[8:12])),
			Base: iface.base, Exponent: iface.exponent, OffsetSeconds: iface.offset}
	}
	if captured > maxRecord || (iface.snap != 0 && captured > iface.snap) {
		return empty, errors.New("captured length exceeds snapshot or 16 MiB")
	}
	// captured is bounded to 16 MiB before conversion and padding.
	// #nosec G115 -- the preceding bound makes the conversion safe.
	length := int(captured)
	padded := (length + 3) &^ 3
	if padded > len(body)-dataStart {
		return empty, errors.New("packet data exceeds block")
	}
	if kind == 3 {
		if padded != len(body)-dataStart {
			return empty, errors.New("unexpected data after simple packet")
		}
	} else if err := ngOptions(body[dataStart+padded:], order, nil); err != nil {
		return empty, fmt.Errorf("packet options: %w", err)
	}
	return FrameRecord{FrameMetadata: FrameMetadata{
		Format: FramePCAPNG, Record: record, SourceOffset: offset, DataOffset: offset + 8 + uint64(dataStart),
		LinkType: iface.link, Section: &section, InterfaceID: &id, InterfaceImplicit: kind == 3,
		BlockType: &kind, DropsCount: drops, SnapshotLength: &iface.snap, Timestamp: stamp, OriginalLength: original,
	}, Bytes: body[dataStart : dataStart+length]}, nil
}
