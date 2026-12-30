package captureimport

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// readPCAP reads classic PCAP 2.4 records in source order. Link-layer
// interpretation is deferred, including for unknown LinkType values.
func readPCAP(input io.Reader, meta *source, visit visitor) error {
	var header [24]byte
	if _, err := io.ReadFull(input, header[:]); err != nil {
		return fmt.Errorf("PCAP global header: %w", err)
	}
	var order binary.ByteOrder
	var exponent uint8
	switch string(header[:4]) {
	case "\xd4\xc3\xb2\xa1":
		order, exponent, meta.byteOrder = binary.LittleEndian, 6, "little"
	case "\xa1\xb2\xc3\xd4":
		order, exponent, meta.byteOrder = binary.BigEndian, 6, "big"
	case "\x4d\x3c\xb2\xa1":
		order, exponent, meta.byteOrder = binary.LittleEndian, 9, "little"
	case "\xa1\xb2\x3c\x4d":
		order, exponent, meta.byteOrder = binary.BigEndian, 9, "big"
	default:
		return errors.New("unsupported PCAP magic")
	}
	if order.Uint16(header[4:6]) != 2 || order.Uint16(header[6:8]) != 4 {
		return errors.New("unsupported classic PCAP version")
	}
	snaplen, linkWord := order.Uint32(header[16:20]), order.Uint32(header[20:24])
	if snaplen == 0 {
		return errors.New("invalid PCAP snapshot length")
	}
	meta.version, meta.versionText = 2, "2.4"
	scale := uint64(1000000)
	if exponent == 9 {
		scale = 1000000000
	}
	offset := uint64(len(header))
	for index := uint64(1); ; index++ {
		var record [16]byte
		if _, err := io.ReadFull(input, record[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("PCAP record %d header: %w", index, err)
		}
		seconds, fraction := order.Uint32(record[:4]), order.Uint32(record[4:8])
		captured, original := order.Uint32(record[8:12]), order.Uint32(record[12:16])
		if uint64(fraction) >= scale {
			return fmt.Errorf("PCAP record %d has invalid timestamp fraction", index)
		}
		if captured > snaplen || captured > maxRecord {
			return fmt.Errorf("PCAP record %d exceeds snapshot length or 16 MiB", index)
		}
		raw := make([]byte, captured)
		if _, err := io.ReadFull(input, raw); err != nil {
			return fmt.Errorf("PCAP record %d frame: %w", index, err)
		}
		ticks := uint64(seconds)*scale + uint64(fraction)
		frame := FrameRecord{FrameMetadata: FrameMetadata{
			Format: FramePCAP, Record: index, SourceOffset: offset, DataOffset: offset + 16,
			LinkType: linkWord & 0xffff, LinkTypeWord: &linkWord, SnapshotLength: &snaplen,
			Timestamp: &FrameTimestamp{Ticks: ticks, Base: 10, Exponent: exponent}, OriginalLength: original,
		}, Bytes: raw}
		nanos := int64(fraction)
		if exponent == 6 {
			nanos *= 1000
		}
		if err := visit(observation{time: time.Unix(int64(seconds), nanos).UTC(), bytes: raw, frame: &frame}); err != nil {
			return fmt.Errorf("PCAP record %d: %w", index, err)
		}
		offset += 16 + uint64(captured)
	}
}

// ReadPCAPStream reads classic PCAP frames in source order without requiring a
// seekable file. Source file identity is absent for a live stream. The visitor
// owns each frame's bytes and may retain them after returning.
func ReadPCAPStream(input io.Reader, visit func(FrameRecord) error) error {
	var meta source
	return readPCAP(input, &meta, func(o observation) error {
		return visit(*o.frame)
	})
}
