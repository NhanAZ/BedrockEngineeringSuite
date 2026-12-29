// Package captureimport normalizes local packet files into separate v1 sessions.
package captureimport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/buildinfo"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const (
	maxSource  = 16 << 30
	maxRecord  = 16 << 20
	maxPackets = 2000000
)

type Result struct {
	ID               string `json:"capture_id"`
	SHA              string `json:"source_sha256"`
	Packets          int    `json:"packets"`
	HeaderErrors     int    `json:"header_errors"`
	ClockAdjustments int    `json:"clock_adjustments"`
	Decoded          int    `json:"decoded,omitempty"`
	Unknown          int    `json:"unknown,omitempty"`
	DecodeErrors     int    `json:"decode_errors,omitempty"`
}

// DecodeOptions enables an explicitly selected local decoder. The caller
// supplies the verified profile and the decoder from its matching runtime.
type DecodeOptions struct {
	Profile bedrockprofile.Provenance
	Decode  func(capture.Event, []byte) capture.Event
}

type observation struct {
	time           time.Time
	direction      capture.Direction
	channel, stage string
	bytes          []byte
	declared       *capture.PacketInfo
	data           map[string]any
	frame          *FrameRecord
}

type source struct {
	start       time.Time
	version     int
	versionText string
	byteOrder   string
	protocol    int
	game        string
	cacheSize   int64
	count       int
}

type visitor func(observation) error

func scan(ctx context.Context, r io.Reader, format string, visit visitor) (source, error) {
	var s source
	if err := ctx.Err(); err != nil {
		return s, err
	}
	var expanded int64
	accept := func(o observation) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.count++
		expanded += int64(len(o.bytes))
		if s.count > maxPackets || expanded > maxSource {
			return errors.New("import exceeds 2000000 packets or 16 GiB of packet bytes")
		}
		if !o.time.IsZero() {
			if s.start.IsZero() {
				s.start = o.time
			}
			if !validTime(o.time) || o.time.After(s.start.Add(time.Duration(1<<63-1))) {
				return errors.New("timestamp outside nanosecond range")
			}
		}
		if visit != nil {
			return visit(o)
		}
		return nil
	}
	var err error
	switch format {
	case "proxypass":
		err = readProxyPass(r, &s, accept)
	case "pcap2":
		err = readPCAP2(r, &s, accept)
	case "pcap":
		err = readPCAP(r, &s, accept)
	case "pcapng":
		err = readPCAPNG(r, &s, accept)
	default:
		return s, errors.New("unsupported input format")
	}
	if err == nil && s.count == 0 {
		err = errors.New("capture contains no packet records")
	}
	if err == nil && s.start.IsZero() {
		s.start = time.Unix(0, 0).UTC()
	}
	return s, err
}

func validTime(t time.Time) bool {
	return t.Equal(time.Unix(0, t.UnixNano()))
}

// Import preflights the entire container before reserving the destination.
// The second parse only reads the preserved, digest-checked source.
func Import(ctx context.Context, format, path, destination string) (Result, error) {
	return importCapture(ctx, format, path, destination, nil)
}

func ImportWithDecoder(ctx context.Context, format, path, destination string, decoder DecodeOptions) (Result, error) {
	if format != "pcap2" || decoder.Decode == nil || decoder.Profile.ProfileID == "" ||
		decoder.Profile.GameVersion == "" || decoder.Profile.Protocol <= 0 || decoder.Profile.DecoderRevision == "" {
		return Result{}, errors.New("BTCP decoding requires an explicit profile and decoder revision")
	}
	return importCapture(ctx, format, path, destination, &decoder)
}

func importCapture(ctx context.Context, format, path, destination string, decoder *DecodeOptions) (Result, error) {
	var result Result
	file, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return result, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSource {
		return result, errors.New("expected a regular source file up to 16 GiB")
	}
	hash := sha256.New()
	size := info.Size()
	meta, err := scan(ctx, io.TeeReader(io.NewSectionReader(file, 0, size), hash), format, nil)
	if err != nil {
		return result, fmt.Errorf("validate %s: %w", format, err)
	}
	result.SHA = hex.EncodeToString(hash.Sum(nil))
	result.ID = format + "-" + result.SHA
	if err := os.Mkdir(destination, 0700); err != nil {
		return result, fmt.Errorf("reserve new capture directory: %w", err)
	}
	now := meta.start
	options := map[string]string{"source_format": format, "source_version": sourceVersion(meta), "source_sha256": result.SHA}
	if meta.byteOrder != "" {
		options["source_byte_order"] = meta.byteOrder
	}
	if meta.protocol > 0 {
		options["source_protocol"] = fmt.Sprint(meta.protocol)
	}
	if meta.game != "" {
		options["source_game_version"] = meta.game
	}
	limitations := []string{"Imported observations only. Source may omit packets. No session verification or resource-pack reconstruction."}
	if decoder != nil {
		for key, value := range decoder.Profile.CaptureValues() {
			options[key] = value
		}
		options["decode_profile_override"] = decoder.Profile.ProfileID
		limitations = append(limitations, "The operator selected the decoder profile. BTCP does not declare a Bedrock protocol. Item registry context is unavailable.")
	} else {
		limitations = append(limitations, "No local body decoding.")
	}
	rawLayers := []string{"import.source", "packet.raw"}
	if format == "pcap" || format == "pcapng" {
		rawLayers = []string{"import.source", "import.frame"}
	}
	recorder, err := capture.New(destination, capture.Options{
		CaptureID: result.ID, GeneratorName: "bedrock-engineering-suite-import", Version: buildinfo.Version, Commit: buildinfo.Commit,
		Now: func() time.Time { return now }, Values: options, WriterQueueCapacity: 1,
		RawLayers:   rawLayers,
		Limitations: limitations,
	})
	if err != nil {
		return result, err
	}
	err = record(ctx, file, size, recorder, format, meta, &now, &result, decoder)
	if err != nil {
		return result, errors.Join(err, recorder.Close("failed", err))
	}
	if err := recorder.Close("closed", nil); err != nil {
		return result, err
	}
	verified, err := capture.Verify(destination)
	if err != nil {
		return result, err
	}
	if len(verified.Issues) > 0 {
		return result, fmt.Errorf("import verification failed with %d issues", len(verified.Issues))
	}
	return result, nil
}

func sourceVersion(meta source) string {
	if meta.versionText != "" {
		return meta.versionText
	}
	return fmt.Sprint(meta.version)
}

func record(ctx context.Context, file *os.File, size int64, r *capture.Recorder, format string, meta source, now *time.Time, result *Result, decoder *DecodeOptions) error {
	details := map[string]any{"format": format, "version": meta.version, "packets": meta.count}
	if meta.versionText != "" {
		details["version"] = meta.versionText
	}
	if meta.byteOrder != "" {
		details["byte_order"] = meta.byteOrder
	}
	if format == "pcap2" {
		details["opaque_cache_bytes"] = meta.cacheSize
	}
	data, err := json.Marshal(details)
	if err != nil {
		return err
	}
	origin, err := r.RecordReader(ctx, capture.Event{Kind: "import.source", Direction: capture.DirectionInternal, Data: data},
		io.NewSectionReader(file, 0, size), size, "application/octet-stream", format+"_source")
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() != size || origin.Blob.SHA256 != result.SHA {
		return errors.New("source changed during import")
	}
	saved, err := os.OpenInRoot(r.Root(), filepath.FromSlash(origin.Blob.Path))
	if err != nil {
		return err
	}
	defer func() { _ = saved.Close() }()
	copied, err := scan(ctx, saved, format, func(o observation) error {
		var record capture.Record
		if o.frame != nil {
			o.frame.SourceSHA256 = result.SHA
			// #nosec G115 -- Import checked the source size against the 16 GiB limit.
			o.frame.SourceSize = uint64(size)
			var err error
			record, err = o.frame.CaptureRecord(origin.Sequence)
			if err != nil {
				return err
			}
		} else {
			record.Event, record.Raw, record.Representation = splitPacket(o)
			record.MediaType = "application/octet-stream"
		}
		event := record.Event
		event.ParentSequence = &origin.Sequence
		if event.Error != nil {
			result.HeaderErrors++
		}
		if o.time.IsZero() {
			event.Annotations = append(event.Annotations, "Source supplied no timestamp. Timeline held at the current time.")
		} else if o.time.Before(*now) {
			result.ClockAdjustments++
			event.Annotations = append(event.Annotations, "Source time precedes the previous event. Timeline held at the previous time.")
			if result.ClockAdjustments == 1 {
				if err := r.AddLimitation("Source clock moved backwards. See source_time or frame timestamp on imported records."); err != nil {
					return err
				}
			}
		} else {
			*now = o.time
		}
		if o.frame == nil {
			o.data["source_time"] = o.time.UTC().Format(time.RFC3339Nano)
			data, err := json.Marshal(o.data)
			if err != nil {
				return err
			}
			event.Data = data
		}
		record.Event = event
		saved, err := r.Record(ctx, record)
		if err != nil {
			return err
		}
		result.Packets++
		if decoder != nil && saved.Kind == "packet.raw" {
			derived := decoder.Decode(saved, record.Raw)
			derived.ParentSequence = &saved.Sequence
			derived.Stage = "offline_profile_decode"
			derived.Channel = saved.Channel
			derived.Direction = saved.Direction
			if _, err := r.Record(ctx, capture.Record{Event: derived}); err != nil {
				return err
			}
			switch derived.Kind {
			case "packet.decoded":
				result.Decoded++
			case "packet.unknown":
				result.Unknown++
			case "packet.decode_error":
				result.DecodeErrors++
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if copied != meta {
		return errors.New("preserved source metadata changed")
	}
	return nil
}

func splitPacket(o observation) (capture.Event, []byte, string) {
	e := capture.Event{Kind: "packet.raw", Direction: o.direction, Channel: o.channel, Stage: o.stage, Packet: o.declared}
	buf := bytes.NewReader(o.bytes)
	var h packet.Header
	if err := h.Read(buf); err != nil {
		e.Kind = "packet.decode_error"
		e.Severity = capture.SeverityError
		e.Error = &capture.ErrorInfo{Operation: "import.header", Message: "Missing or unreadable packet header"}
		return e, o.bytes, "unparsed_packet"
	}
	o.data["header_hex"] = hex.EncodeToString(o.bytes[:len(o.bytes)-buf.Len()])
	if e.Packet == nil {
		e.Packet = &capture.PacketInfo{ID: h.PacketID, SenderSubClient: h.SenderSubClient, TargetSubClient: h.TargetSubClient}
	} else if e.Packet.ID != h.PacketID || (o.data["observation"] != nil && (e.Packet.SenderSubClient != h.SenderSubClient || e.Packet.TargetSubClient != h.TargetSubClient)) {
		e.Kind = "packet.decode_error"
		e.Severity = capture.SeverityError
		e.Error = &capture.ErrorInfo{Operation: "import.header", Message: "Packet header disagrees with source metadata"}
		return e, o.bytes, "unparsed_packet"
	}
	e.Packet.SenderSubClient = h.SenderSubClient
	e.Packet.TargetSubClient = h.TargetSubClient
	return e, o.bytes[len(o.bytes)-buf.Len():], "packet_payload"
}
