package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/analysis"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrock"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/captureimport"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/terminal"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/worldsave"
)

type inspectOptions struct {
	palette                           string
	texturePacks                      []string
	mergeOffsets                      [][3]int32
	precedence                        string
	worldDimension                    *int32
	kind, name, direction, channel    string
	connection, stage, status, format string
	excluded                          map[string]bool
	sequences, excludedIDs            *analysis.NumberSet
	excludedConnection                string
	parent                            uint64
	since, until                      time.Duration
	hop                               int
	id                                *uint32
	sequence, from, to, limit         uint64
	minBytes, maxBytes                *int64
	needle                            []byte
	fields                            []fieldMatch
	display                           *analysis.DisplayFilter
	interval                          time.Duration
}

func inspectFlags(w io.Writer, o *inspectOptions) *flag.FlagSet {
	f := flag.NewFlagSet("inspect", flag.ContinueOnError)
	f.SetOutput(w)
	f.StringVar(&o.kind, "kind", "", "exact event `kind`")
	f.Func("display-filter", "one boolean `expression`, e.g. failed or (received and frame.len >= 1024)", func(expr string) error {
		if o.display != nil {
			return errors.New("combine terms in a single display filter")
		}
		var err error
		o.display, err = analysis.ParseDisplayFilter(expr)
		return err
	})
	f.StringVar(&o.name, "packet", "", "exact decoded packet `name`")
	f.Func("exclude-packet", "exclude an exact packet `name` (repeatable)", func(name string) error {
		if name == "" {
			return errors.New("expected a packet name")
		}
		if o.excluded == nil {
			o.excluded = make(map[string]bool)
		}
		o.excluded[name] = true
		return nil
	})
	f.StringVar(&o.direction, "direction", "", "event `direction` (client_to_server, server_to_client, internal or unknown)")
	f.StringVar(&o.channel, "channel", "", "exact event `channel`")
	f.StringVar(&o.connection, "connection", "", "exact connection `ID`")
	f.StringVar(&o.excludedConnection, "exclude-connection", "", "exclude one exact connection `ID`")
	f.Func("sequences", "comma-separated `list` of up to 512 decimal event sequences", func(value string) error {
		if o.sequences != nil {
			return errors.New("provide one sequence list")
		}
		var err error
		o.sequences, err = analysis.ParseNumbers(value, false)
		return err
	})
	f.Func("exclude-ids", "hide a comma-separated `list` of up to 512 decimal or 0x packet IDs", func(value string) error {
		if o.excludedIDs != nil {
			return errors.New("provide one exclusion list")
		}
		var err error
		o.excludedIDs, err = analysis.ParseNumbers(value, true)
		return err
	})
	f.StringVar(&o.stage, "stage", "", "exact observation `stage`")
	f.StringVar(&o.status, "decode-status", "", "exact packet decode `status`")
	f.IntVar(&o.hop, "hop", 0, "connection hop, zero matches all")
	f.Uint64Var(&o.sequence, "sequence", 0, "single event sequence, zero matches all")
	f.Uint64Var(&o.from, "from-sequence", 0, "minimum event sequence")
	f.Uint64Var(&o.to, "to-sequence", 0, "maximum event sequence, zero keeps all")
	f.Uint64Var(&o.parent, "parent-sequence", 0, "direct children of this sequence, zero matches all")
	f.DurationVar(&o.since, "since", 0, "inclusive elapsed time from capture start")
	f.DurationVar(&o.until, "until", 0, "exclusive elapsed time from capture start, zero keeps all")
	f.Uint64Var(&o.limit, "limit", 0, "maximum matching events, zero keeps all")
	f.Func("packet-id", "packet `ID` in decimal or 0x hex", func(value string) error {
		base := 10
		if strings.HasPrefix(value, "0x") {
			base = 16
			value = value[2:]
		}
		id, err := strconv.ParseUint(value, base, 32)
		if err != nil {
			return errors.New("use a 32-bit unsigned decimal or 0x hexadecimal packet ID")
		}
		n := uint32(id)
		o.id = &n
		return nil
	})
	for name, target := range map[string]**int64{"min-bytes": &o.minBytes, "max-bytes": &o.maxBytes} {
		f.Func(name, "inclusive size bound in `bytes` (requires a blob)", func(value string) error {
			size, err := strconv.ParseInt(value, 10, 64)
			if err != nil || size < 0 {
				return errors.New("expected a nonnegative byte count")
			}
			*target = &size
			return nil
		})
	}
	for _, name := range []string{"contains-text", "contains-hex"} {
		usage := "match exact UTF-8 `text` in a blob (one pattern up to 64 KiB)"
		if name == "contains-hex" {
			usage = "match contiguous `hex` bytes in a blob (one pattern up to 64 KiB)"
		}
		f.Func(name, usage, func(value string) error {
			if len(o.needle) > 0 {
				return errors.New("only one blob pattern is allowed")
			}
			pattern := []byte(value)
			if name == "contains-hex" {
				var err error
				pattern, err = hex.DecodeString(value)
				if err != nil {
					return err
				}
			}
			if len(pattern) == 0 || len(pattern) > 64<<10 {
				return errors.New("expected 1 to 65536 bytes")
			}
			o.needle = pattern
			return nil
		})
	}
	f.Func("field", "match a JSON scalar in event.data with `/pointer=JSON` (repeatable)", func(value string) error {
		field, err := parseField(value)
		if err != nil {
			return err
		}
		o.fields = append(o.fields, field)
		return nil
	})
	f.StringVar(&o.palette, "block-palette", "", "network NBT `file` for world, world-png, map-art or mcworld")
	f.Func("texture-pack", "local resource pack `directory` for world-png, highest priority first (repeatable)", func(path string) error {
		if path == "" || len(o.texturePacks) >= 16 {
			return errors.New("provide up to 16 nonempty texture pack directories")
		}
		o.texturePacks = append(o.texturePacks, path)
		return nil
	})
	f.Func("world-dimension", "dimension `ID` for world-png (default 0)", func(value string) error {
		id, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return errors.New("expected a signed 32-bit dimension ID")
		}
		n := int32(id)
		o.worldDimension = &n
		return nil
	})
	f.StringVar(&o.format, "format", "jsonl", "output `format` from the list above")
	f.Func("merge-offset", "world-merge block offset `X,Y,Z` for each input, in order (repeatable)", func(value string) error {
		parts := strings.Split(value, ",")
		if len(parts) != 3 || len(o.mergeOffsets) >= 16 {
			return errors.New("provide up to 16 X,Y,Z offsets")
		}
		var offset [3]int32
		for i, part := range parts {
			n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 32)
			if err != nil {
				return errors.New("offset coordinates must be signed 32-bit integers")
			}
			offset[i] = int32(n) // #nosec G115 -- Parsed as a signed 32-bit integer.
		}
		o.mergeOffsets = append(o.mergeOffsets, offset)
		return nil
	})
	f.StringVar(&o.precedence, "precedence", "", "world-merge conflict precedence `first|last`")
	f.Func("interval", "positive `duration` per stats bucket, for example 1s", func(value string) error {
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			return errors.New("expected a positive interval")
		}
		o.interval = d
		return nil
	})
	return f
}

func (o inspectOptions) validate() error {
	if !validDirectionFilter(o.direction) {
		return errors.New("--direction must be client_to_server, server_to_client, internal or unknown")
	}
	switch {
	case o.since < 0 || o.until < 0:
		return errors.New("--since and --until must be zero or positive")
	case o.until != 0 && o.since >= o.until:
		return errors.New("--since must be earlier than --until. Use --until 0 for no end time")
	case o.hop < 0:
		return errors.New("--hop must be positive or zero for all hops")
	case o.to != 0 && o.to < o.from:
		return errors.New("--from-sequence cannot exceed --to-sequence")
	case o.sequence != 0 && (o.from != 0 || o.to != 0):
		return errors.New("choose --sequence or a range with --from-sequence and --to-sequence")
	case o.minBytes != nil && o.maxBytes != nil && *o.minBytes > *o.maxBytes:
		return errors.New("--min-bytes cannot exceed --max-bytes")
	}
	if o.interval != 0 && o.format != "stats" {
		return errors.New("--interval requires --format stats")
	}
	if o.palette != "" && o.format != "world" && o.format != "mcworld" && o.format != "world-png" && o.format != "map-art" {
		return errors.New("--block-palette requires --format world, world-png, map-art or mcworld")
	}
	if (len(o.texturePacks) != 0 || o.worldDimension != nil) && o.format != "world-png" {
		return errors.New("--texture-pack and --world-dimension require --format world-png")
	}
	if (len(o.mergeOffsets) != 0 || o.precedence != "") && o.format != "world-merge" {
		return errors.New("--merge-offset and --precedence require --format world-merge")
	}
	switch o.format {
	case "jsonl", "summary", "text", "csv", "stats", "maps", "fields", "frames", "world", "world-save", "world-records", "world-blocks", "world-actors":
	case "mcworld":
		if o.palette == "" {
			return errors.New("--format mcworld requires --block-palette")
		}
	case "world-png":
		if o.palette == "" {
			return errors.New("--format world-png requires --block-palette")
		}
	case "map-art":
		if o.palette == "" {
			return errors.New("--format map-art requires --block-palette")
		}
	case "raw":
		if o.sequence == 0 {
			return errors.New("--format raw requires a positive --sequence")
		}
	case "pcapng":
		if o.kind != "packet.raw" && o.kind != "transport.payload" && o.kind != "transport.datagram" {
			return errors.New("--format pcapng requires --kind packet.raw, transport.payload or transport.datagram")
		}
	case "world-merge":
		if o.precedence != "first" && o.precedence != "last" {
			return errors.New("--format world-merge requires --precedence first or last")
		}
	default:
		return fmt.Errorf("unsupported format %q", o.format)
	}
	return nil
}

func (o inspectOptions) matches(e capture.Event) bool {
	if o.format == "map-art" && !bedrock.IsWorldEvent(e) && !bedrock.IsMapUpdate(e) {
		return false
	}
	if o.format == "fields" && e.Kind != "packet.raw" && e.Kind != "transport.datagram" && e.Kind != "import.frame" {
		return false
	}
	if o.format == "frames" && e.Kind != "transport.datagram" {
		return false
	}
	if (o.format == "mcworld" || o.format == "world-png") && e.Direction == capture.DirectionClientToServer {
		return false
	}
	if (o.format == "world" || o.format == "mcworld" || o.format == "world-png") && !bedrock.IsWorldEvent(e) {
		return false
	}
	if o.format == "maps" && !bedrock.IsMapUpdate(e) {
		return false
	}
	if o.display != nil && !o.display.Matches(&e) {
		return false
	}
	if o.sequences != nil && !o.sequences.Has(e.Sequence) ||
		o.excludedConnection != "" && e.ConnectionID == o.excludedConnection ||
		e.Packet != nil && o.excludedIDs.Has(uint64(e.Packet.ID)) {
		return false
	}
	if o.parent != 0 && (e.ParentSequence == nil || *e.ParentSequence != o.parent) ||
		o.since != 0 && time.Duration(e.ElapsedNano) < o.since || o.until != 0 && time.Duration(e.ElapsedNano) >= o.until ||
		e.Packet != nil && o.excluded[e.Packet.Name] {
		return false
	}
	if e.Sequence < o.from || o.to != 0 && e.Sequence > o.to || o.sequence != 0 && e.Sequence != o.sequence ||
		o.kind != "" && e.Kind != o.kind || o.direction != "" && string(e.Direction) != o.direction ||
		o.channel != "" && e.Channel != o.channel || o.connection != "" && e.ConnectionID != o.connection ||
		o.hop != 0 && e.Hop != o.hop || o.stage != "" && o.stage != e.Stage {
		return false
	}
	if o.name != "" || o.status != "" || o.id != nil {
		p := e.Packet
		if p == nil || o.name != "" && p.Name != o.name || o.status != "" && p.DecodeStatus != o.status || o.id != nil && p.ID != *o.id {
			return false
		}
	}
	if o.minBytes != nil || o.maxBytes != nil || len(o.needle) > 0 {
		if e.Blob == nil || o.minBytes != nil && e.Blob.Size < *o.minBytes || o.maxBytes != nil && e.Blob.Size > *o.maxBytes {
			return false
		}
	}
	if len(o.fields) > 0 {
		var data any
		dec := json.NewDecoder(bytes.NewReader(e.Data))
		dec.UseNumber()
		if dec.Decode(&data) != nil {
			return false
		}
		for _, field := range o.fields {
			if !field.matches(data) {
				return false
			}
		}
	}
	return true
}

type fieldMatch struct {
	path  []string
	value any
}

func parseField(value string) (fieldMatch, error) {
	path, raw, ok := strings.Cut(value, "=")
	if !ok || !strings.HasPrefix(path, "/") || !json.Valid([]byte(raw)) {
		return fieldMatch{}, errors.New("expected /pointer=JSON")
	}
	field := fieldMatch{path: strings.Split(path[1:], "/")}
	for i, key := range field.path {
		if strings.Contains(strings.NewReplacer("~1", "", "~0", "").Replace(key), "~") {
			return fieldMatch{}, errors.New("invalid JSON pointer escape")
		}
		field.path[i] = strings.NewReplacer("~1", "/", "~0", "~").Replace(key)
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&field.value); err != nil {
		return fieldMatch{}, err
	}
	switch field.value.(type) {
	case []any, map[string]any:
		return fieldMatch{}, errors.New("expected a scalar field value")
	}
	return field, nil
}

func (f fieldMatch) matches(value any) bool {
	for _, key := range f.path {
		switch obj := value.(type) {
		case map[string]any:
			var exists bool
			value, exists = obj[key]
			if !exists {
				return false
			}
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(obj) || strconv.Itoa(index) != key {
				return false
			}
			value = obj[index]
		default:
			return false
		}
	}
	return value == f.value
}

func runInspect(args []string, stdout, stderr io.Writer) int {
	var o inspectOptions
	flags := inspectFlags(stderr, &o)
	if code, done := parseOptions(flags, args, stdout, stderr); done {
		return code
	}
	if flags.NArg() < 1 || flags.NArg() > 32 || (flags.NArg() != 1 && o.format != "mcworld" && o.format != "world-merge") {
		return usageError(stderr, flags.Name(), "Provide one capture directory or world-save path. Only --format mcworld accepts up to 32 directories.")
	}
	if err := o.validate(); err != nil {
		return usageError(stderr, flags.Name(), err.Error())
	}
	if o.format == "world-save" || o.format == "world-records" || o.format == "world-blocks" || o.format == "world-actors" {
		var other string
		flags.Visit(func(f *flag.Flag) {
			if f.Name != "format" {
				other = f.Name
			}
		})
		if other != "" {
			return usageError(stderr, flags.Name(), "World save formats cannot be combined with capture filters or other options.")
		}
	}
	if o.format == "world-merge" {
		if flags.NArg() < 2 || flags.NArg() > 16 || len(o.mergeOffsets) != flags.NArg() {
			return usageError(stderr, flags.Name(), "World merge requires 2 to 16 paths and one --merge-offset per path.")
		}
		var other string
		flags.Visit(func(f *flag.Flag) {
			if f.Name != "format" && f.Name != "merge-offset" && f.Name != "precedence" {
				other = f.Name
			}
		})
		if other != "" {
			return usageError(stderr, flags.Name(), "World merge cannot be combined with capture filters or other options.")
		}
		inputs := make([]worldsave.MergeSource, flags.NArg())
		for i, path := range flags.Args() {
			inputs[i] = worldsave.MergeSource{Path: path, Offset: o.mergeOffsets[i]}
		}
		return runWorldMerge(inputs, o.precedence, stdout, stderr)
	}
	if o.format == "world-records" {
		return runWorldRecords(flags.Arg(0), stdout, stderr)
	}
	if o.format == "world-blocks" {
		return runWorldBlocks(flags.Arg(0), stdout, stderr)
	}
	if o.format == "world-actors" {
		return runWorldActors(flags.Arg(0), stdout, stderr)
	}
	if err := o.inspect(flags.Arg(0), stdout, stderr, flags.Args()[1:]...); err != nil {
		var limit *bedrock.WorldLimitError
		if errors.As(err, &limit) {
			if encodeErr := json.NewEncoder(stderr).Encode(struct {
				Kind string `json:"kind"`
				*bedrock.WorldLimitError
			}{Kind: "world.limit", WorldLimitError: limit}); encodeErr == nil {
				return 1
			}
		}
		terminal.Log(stderr, "ERROR", "Inspect capture - %v", err)
		return 1
	}
	return 0
}

func runWorldMerge(inputs []worldsave.MergeSource, precedence string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	enc := json.NewEncoder(stdout)
	report, err := worldsave.Merge(ctx, inputs, precedence, func(s worldsave.MergedSection) error {
		return enc.Encode(struct {
			Kind    string                  `json:"kind"`
			Section worldsave.MergedSection `json:"section"`
		}{"world.merge_section", s})
	}, func(a worldsave.MergedActor) error {
		return enc.Encode(struct {
			Kind  string                `json:"kind"`
			Actor worldsave.MergedActor `json:"actor"`
		}{"world.merge_actor", a})
	})
	if err != nil {
		_ = json.NewEncoder(stderr).Encode(struct {
			Kind   string                `json:"kind"`
			Report worldsave.MergeReport `json:"report"`
		}{"world.merge_report", report})
		return 1
	}
	if err := enc.Encode(struct {
		Kind   string                `json:"kind"`
		Report worldsave.MergeReport `json:"report"`
	}{"world.merge_report", report}); err != nil {
		terminal.Log(stderr, "ERROR", "Write world merge report - %v", err)
		return 1
	}
	return 0
}

func runWorldRecords(source string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	enc := json.NewEncoder(stdout)
	report, err := worldsave.Read(ctx, source, func(s worldsave.Source) error {
		return enc.Encode(struct {
			Kind   string           `json:"kind"`
			Source worldsave.Source `json:"source"`
		}{"world.source", s})
	}, func(r worldsave.Record) error {
		return enc.Encode(struct {
			Kind   string           `json:"kind"`
			Record worldsave.Record `json:"record"`
		}{"world.record", r})
	})
	if errors.Is(err, worldsave.ErrUnsupported) {
		_ = json.NewEncoder(stderr).Encode(struct {
			Kind   string               `json:"kind"`
			Report worldsave.ReadReport `json:"report"`
		}{"world.read_report", report})
		return 1
	}
	if err == nil {
		err = enc.Encode(struct {
			Kind   string               `json:"kind"`
			Report worldsave.ReadReport `json:"report"`
		}{"world.read_report", report})
	}
	if err != nil {
		terminal.Log(stderr, "ERROR", "Inspect world save - %v", err)
		return 1
	}
	return 0
}

func runWorldBlocks(source string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	enc := json.NewEncoder(stdout)
	report, err := worldsave.MapBlocks(ctx, source, func(s worldsave.BlockSection) error {
		return enc.Encode(struct {
			Kind    string                 `json:"kind"`
			Section worldsave.BlockSection `json:"section"`
		}{"world.block_section", s})
	})
	if errors.Is(err, worldsave.ErrUnsupported) {
		_ = json.NewEncoder(stderr).Encode(struct {
			Kind   string                `json:"kind"`
			Report worldsave.BlockReport `json:"report"`
		}{"world.block_report", report})
		return 1
	}
	if err == nil {
		err = enc.Encode(struct {
			Kind   string                `json:"kind"`
			Report worldsave.BlockReport `json:"report"`
		}{"world.block_report", report})
	}
	if err != nil {
		terminal.Log(stderr, "ERROR", "Map world blocks - %v", err)
		return 1
	}
	return 0
}

func runWorldActors(source string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	enc := json.NewEncoder(stdout)
	report, err := worldsave.MapActors(ctx, source, func(a worldsave.Actor) error {
		return enc.Encode(struct {
			Kind  string          `json:"kind"`
			Actor worldsave.Actor `json:"actor"`
		}{"world.actor", a})
	})
	if errors.Is(err, worldsave.ErrUnsupported) {
		_ = json.NewEncoder(stderr).Encode(struct {
			Kind   string                `json:"kind"`
			Report worldsave.ActorReport `json:"report"`
		}{"world.actor_report", report})
		return 1
	}
	if err == nil {
		err = enc.Encode(struct {
			Kind   string                `json:"kind"`
			Report worldsave.ActorReport `json:"report"`
		}{"world.actor_report", report})
	}
	if err != nil {
		terminal.Log(stderr, "ERROR", "Map world actors - %v", err)
		return 1
	}
	return 0
}

func (o inspectOptions) inspect(root string, out, stderr io.Writer, extra ...string) (result error) {
	ctx := context.Background()
	if o.format == "world-save" {
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		report, err := worldsave.Inspect(ctx, root)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(report)
	}
	if o.format == "mcworld" || o.format == "world-png" || o.format == "map-art" {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
	}
	binaryOutput := o.format == "mcworld" || o.format == "world-png" || o.format == "pcapng" || o.format == "raw"
	if binaryOutput {
		if file, ok := out.(*os.File); ok {
			info, err := file.Stat()
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeCharDevice != 0 {
				return errors.New("redirect binary output to a file or pipe")
			}
		}
	}
	verification, err := capture.Verify(root)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, issue := range verification.Issues {
		terminal.Log(stderr, "ERROR", "Capture issue - %s", issue)
	}
	var cursor *capture.Cursor
	var buffer []byte
	if binaryOutput || len(o.needle) > 0 || o.format == "maps" || o.format == "map-art" || o.format == "fields" || o.format == "world" || o.format == "frames" {
		if len(verification.Issues) > 0 || (verification.Manifest.Status != "closed" && verification.Manifest.Status != "failed") {
			return errors.New("blob search, fields, frames, maps, world and binary output require a verified capture with status closed or failed")
		}
		cursor, err = capture.OpenCursor(root)
		if err != nil {
			return err
		}
		defer func() { _ = cursor.Close() }()
		buffer = make([]byte, (128<<10)+max(0, len(o.needle)-1))
	}
	output := inspectionOutput{ctx: ctx, manifest: verification.Manifest, format: o.format, w: out, cursor: cursor, buffer: buffer, texturePacks: o.texturePacks}
	if o.worldDimension != nil {
		output.worldDimension = *o.worldDimension
	}
	if o.format == "world" || o.format == "mcworld" || o.format == "world-png" || o.format == "map-art" {
		output.world, err = bedrock.NewWorld(verification.Manifest)
		if err != nil {
			return err
		}
		if o.format == "mcworld" || o.format == "world-png" {
			if err = output.world.EnablePaging(); err != nil {
				return err
			}
			defer func() { result = errors.Join(result, output.world.Close()) }()
		}
		if o.palette != "" {
			file, err := os.Open(o.palette)
			if err != nil {
				return err
			}
			defer func() { _ = file.Close() }()
			if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
				return errors.New("block palette must be a regular file")
			}
			if err := output.world.ReadBlockPalette(file); err != nil {
				return err
			}
		}
	}
	if o.format == "maps" || o.format == "map-art" {
		output.maps, err = bedrock.NewMapTextures(verification.Manifest)
		if err != nil {
			return err
		}
	}
	if err := output.start(o.interval); err != nil {
		return err
	}
	matched, err := o.scanSelection(root, &output, len(verification.Issues) == 0)
	if err != nil {
		return err
	}
	if o.format == "mcworld" || o.format == "world-png" {
		if err := output.world.FinishSourceContext(ctx, cursor); err != nil {
			return err
		}
		for i, path := range extra {
			if err := o.overlay(ctx, path, output.world); err != nil {
				return fmt.Errorf("world source %d: %w", i+2, err)
			}
		}
	}
	if o.format == "raw" && matched == 0 {
		return errors.New("no matching event for raw output")
	}
	if err := output.finish(verification.Manifest.CaptureID, stderr); err != nil {
		return err
	}
	var report string
	var issues int
	switch {
	case output.frames != nil:
		report, issues = "Frame", output.frames.IssueCount()
		if matched == 0 {
			terminal.Log(stderr, "WARN", "No datagrams selected. Check the filters and whether capture used --raknet-datagrams.")
		}
	case output.world != nil:
		report, issues = "World", output.world.IssueCount()
		if matched == 0 {
			terminal.Log(stderr, "WARN", "No world observations selected. Check the filters and server-to-client traffic.")
		}
	}
	if issues > 0 {
		noun := "issues"
		if issues == 1 {
			noun = "issue"
		}
		if o.format == "mcworld" {
			terminal.Log(stderr, "WARN", "Partial world with %d %s. See bedrock-engineering-suite.json.", issues, noun)
		} else {
			terminal.Log(stderr, "WARN", "%s report has %d %s. See issues in the summary for sequences and reasons.", report, issues, noun)
		}
	}
	if output.maps != nil && len(output.maps.Rejected) > 0 {
		terminal.Log(stderr, "WARN", "Map report excludes %d invalid or unsupported updates. See rejected for sequences and reasons.", len(output.maps.Rejected))
	}
	if len(verification.Issues) > 0 {
		return errors.New("capture verification failed")
	}
	return nil
}

// Keep the previous chunk's suffix immediately before the next read so a
// pattern crossing a read boundary is visible to bytes.Contains.
func blobContains(cursor *capture.Cursor, ref capture.BlobRef, buffer, needle []byte) (bool, error) {
	overlap := len(needle) - 1
	found := false
	err := cursor.VisitBlob(ref, buffer[overlap:], func(offset int64, chunk []byte) error {
		if found {
			return nil
		}
		window := chunk
		if offset != 0 {
			window = buffer[:overlap+len(chunk)]
		}
		found = bytes.Contains(window, needle)
		if len(chunk) >= overlap {
			copy(buffer[:overlap], chunk[len(chunk)-overlap:])
		}
		return nil
	})
	return found, err
}

func (o inspectOptions) scanSelection(root string, output *inspectionOutput, verified bool) (uint64, error) {
	done := errors.New("selection complete")
	// Bound memoization independently from the number of blob references.
	hits := make(map[string]bool)
	var matched uint64
	var pairs captureimport.DecodedPairs
	importedMaps := output.maps != nil && captureimport.SelectedBTCPProfile(output.manifest)
	importedWorld := output.world != nil && captureimport.SelectedBTCPProfile(output.manifest)
	err := capture.ScanEvents(root, func(e capture.Event) error {
		if output.ctx != nil {
			if err := output.ctx.Err(); err != nil {
				return err
			}
		}
		var decoded capture.Event
		if importedMaps || importedWorld {
			raw, paired := pairs.Observe(e)
			if !paired {
				return nil
			}
			decoded, e = e, raw
		}
		if verified && (o.to != 0 && e.Sequence > o.to || o.sequence != 0 && e.Sequence > o.sequence) {
			return done
		}
		if !o.matches(e) {
			return nil
		}
		if len(o.needle) > 0 {
			found, known := hits[e.Blob.SHA256]
			if !known {
				var err error
				found, err = blobContains(output.cursor, *e.Blob, output.buffer, o.needle)
				if err != nil {
					return err
				}
				if len(hits) < 65536 {
					hits[e.Blob.SHA256] = found
				}
			}
			if !found {
				return nil
			}
		}
		if importedMaps && (o.format == "maps" || bedrock.IsMapUpdate(e)) {
			if err := output.maps.AddDecoded(e, decoded, output.cursor); err != nil {
				return err
			}
		} else if importedWorld {
			if err := output.world.AddDecoded(e, decoded, output.cursor); err != nil {
				return err
			}
		} else if err := output.event(e); err != nil {
			return err
		}
		matched++
		if matched == o.limit || o.sequence != 0 {
			return done
		}
		return nil
	})
	if err != nil && !errors.Is(err, done) {
		return 0, err
	}

	return matched, nil
}

func (o inspectOptions) overlay(ctx context.Context, root string, w *bedrock.World) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	check, err := capture.Verify(root)
	if err != nil {
		return err
	}
	if len(check.Issues) != 0 || (check.Manifest.Status != "closed" && check.Manifest.Status != "failed") {
		return errors.New("merge requires verified captures with status closed or failed")
	}
	if err := w.NextSource(check.Manifest); err != nil {
		return err
	}
	cursor, err := capture.OpenCursor(root)
	if err != nil {
		return err
	}
	defer func() { _ = cursor.Close() }()
	output := inspectionOutput{ctx: ctx, format: o.format, world: w, cursor: cursor, buffer: make([]byte, (128<<10)+max(0, len(o.needle)-1))}
	if _, err = o.scanSelection(root, &output, true); err != nil {
		return err
	}
	return w.FinishSourceContext(ctx, cursor)
}
