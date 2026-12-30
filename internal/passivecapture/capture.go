// Package passivecapture records local interface frames from an independently
// installed dumpcap. It never opens a forwarding or packet injection path.
package passivecapture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/captureimport"
)

const frameSchema = "bedrockdebugproxy.interface.frame.v1"

type Interface struct {
	Name              string `json:"name"`
	FriendlyName      string `json:"friendly_name,omitempty"`
	VendorDescription string `json:"vendor_description,omitempty"`
	Type              *int   `json:"type,omitempty"`
}

type Backend struct{ path string }

// Resolve uses only an operator-installed executable. Relative explicit paths
// and executable lookups from the current directory are rejected.
func Resolve(path string) (Backend, error) {
	if path == "" {
		var err error
		path, err = exec.LookPath("dumpcap")
		if err != nil {
			return Backend{}, fmt.Errorf("dumpcap unavailable: %w", err)
		}
	} else if !filepath.IsAbs(path) {
		return Backend{}, errors.New("dumpcap path must be absolute")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return Backend{}, err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Backend{}, fmt.Errorf("dumpcap executable unavailable: %s", path)
	}
	return Backend{path: path}, nil
}

// limitedBuffer bounds diagnostic and enumeration output from the subprocess.
type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buffer.Len() {
		return 0, errors.New("dumpcap output exceeds limit")
	}
	return b.buffer.Write(p)
}

func (b *limitedBuffer) String() string { return b.buffer.String() }
func (b *limitedBuffer) Bytes() []byte  { return b.buffer.Bytes() }

func localInterface(name string) bool {
	lower := strings.ToLower(name)
	if name == "" || name == "-" || lower == "any" ||
		strings.ContainsAny(name, "/\r\n\x00") ||
		strings.HasPrefix(lower, `\\.\pipe\`) || strings.HasPrefix(lower, `\\?\pipe\`) {
		return false
	}
	// dumpcap interprets numeric arguments as interface indexes.
	return strings.Trim(name, "0123456789") != ""
}

// Interfaces returns only local named interfaces. The machine-readable format
// is checked strictly because dumpcap may change it between releases.
func (b Backend) Interfaces(ctx context.Context) ([]Interface, error) {
	if b.path == "" {
		return nil, errors.New("dumpcap unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// #nosec G204 -- The operator selects the local backend; arguments are fixed.
	cmd := exec.CommandContext(ctx, b.path, "-D", "-M")
	out := &limitedBuffer{limit: 1 << 20}
	diagnostic := &limitedBuffer{limit: 64 << 10}
	cmd.Stdout, cmd.Stderr = out, diagnostic
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("list dumpcap interfaces: %w: %s", err, strings.TrimSpace(diagnostic.String()))
	}
	var entries []map[string]struct {
		FriendlyName      string `json:"friendly_name"`
		VendorDescription string `json:"vendor_description"`
		Type              *int   `json:"type"`
	}
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
		return nil, fmt.Errorf("unsupported dumpcap interface listing: %w", err)
	}
	result := make([]Interface, 0)
	seen := make(map[string]bool)
	for _, entry := range entries {
		if len(entry) != 1 {
			return nil, errors.New("invalid dumpcap interface listing")
		}
		for name, details := range entry {
			if localInterface(name) && !seen[name] {
				seen[name] = true
				result = append(result, Interface{name, details.FriendlyName, details.VendorDescription, details.Type})
			}
		}
	}
	slices.SortFunc(result, func(a, b Interface) int { return strings.Compare(a.Name, b.Name) })
	return result, nil
}

type frameData struct {
	Schema             string                        `json:"schema"`
	Interface          string                        `json:"interface"`
	Record             uint64                        `json:"record,string"`
	LinkType           uint32                        `json:"link_type"`
	LinkTypeWord       *uint32                       `json:"link_type_word"`
	SnapshotLength     *uint32                       `json:"snapshot_length"`
	Timestamp          *captureimport.FrameTimestamp `json:"timestamp"`
	CapturedLength     int                           `json:"captured_length"`
	OriginalLength     uint32                        `json:"original_length"`
	Truncated          bool                          `json:"truncated"`
	LengthInconsistent bool                          `json:"length_inconsistent"`
}

func recordData(r *capture.Recorder, kind string, data any, raw []byte, parent *uint64) (capture.Event, error) {
	encoded, err := json.Marshal(data)
	if err != nil {
		return capture.Event{}, err
	}
	return r.Record(context.Background(), capture.Record{
		Event: capture.Event{Kind: kind, Channel: "passive_interface", Direction: capture.DirectionUnknown,
			Data: encoded, ParentSequence: parent},
		Raw: raw, MediaType: "application/octet-stream", Representation: "link_layer_frame",
	})
}

// Capture requires an exact enumerated interface name. Cancellation stops the
// backend; a backend exit before cancellation is an interface/capture failure.
func (b Backend) Capture(ctx context.Context, name string, recorder *capture.Recorder) error {
	if !localInterface(name) || recorder == nil {
		return errors.New("an explicit local interface and recorder are required")
	}
	interfaces, err := b.Interfaces(ctx)
	if err != nil {
		return err
	}
	var selected Interface
	for _, item := range interfaces {
		if item.Name == name {
			selected = item
			break
		}
	}
	if selected.Name == "" {
		return fmt.Errorf("local interface not available: %s", name)
	}
	start, err := recordData(recorder, "interface.start", map[string]any{
		"interface": selected, "backend": "dumpcap", "executable": b.path,
		"format": "pcap", "promiscuous_requested": false, "snapshot_length_requested": 0,
	}, nil, nil)
	if err != nil {
		return err
	}
	// Arguments are fixed and passed directly without a shell. Only the
	// enumerated local interface is accepted.
	// #nosec G204 -- The operator selects the backend and name is an enumerated local interface.
	cmd := exec.CommandContext(ctx, b.path, "-i", name, "-p", "-s", "0", "-F", "pcap", "-q", "-w", "-")
	cmd.WaitDelay = 2 * time.Second
	diagnostic := &limitedBuffer{limit: 64 << 10}
	cmd.Stderr = diagnostic
	pipe, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	var truncated uint64
	var recordingError error
	if err == nil {
		// Close the pipe on cancellation even if an inherited handle keeps it
		// open after the backend exits.
		done := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				_ = pipe.Close()
			case <-done:
			}
		}()
		err = captureimport.ReadPCAPStream(pipe, func(frame captureimport.FrameRecord) error {
			captured := len(frame.Bytes)
			data := frameData{frameSchema, name, frame.Record, frame.LinkType, frame.LinkTypeWord,
				frame.SnapshotLength, frame.Timestamp, captured, frame.OriginalLength,
				uint64(captured) < uint64(frame.OriginalLength), uint64(captured) > uint64(frame.OriginalLength)}
			if data.Truncated {
				truncated++
			}
			_, recordingError = recordData(recorder, "interface.frame", data, frame.Bytes, &start.Sequence)
			return recordingError
		})
		close(done)
		// A live stream ending without cancellation is unexpected, including
		// a clean EOF. Do not leave a backend running with a closed pipe.
		if ctx.Err() == nil {
			_ = cmd.Process.Kill()
		}
		err = errors.Join(err, cmd.Wait())
	} else if pipe != nil {
		_ = pipe.Close()
	}
	var lossErr error
	if truncated != 0 {
		lossErr = recorder.AddLoss(0, truncated, "interface frames were truncated by the capture backend")
	}
	stopped := ctx.Err() != nil
	if stopped {
		// Cancellation may interrupt a partial record or leave backend buffers
		// unread. Complete frames already accepted remain in the capture.
		err = errors.Join(recordingError, lossErr, recorder.Err(),
			recorder.AddLimitation("passive capture stopped by cancellation; buffered frames may be unobserved"))
	} else {
		err = errors.Join(err, lossErr)
		if err == nil {
			err = errors.New("dumpcap stream ended unexpectedly")
		}
		err = fmt.Errorf("passive capture stopped: %w: %s", err, strings.TrimSpace(diagnostic.String()))
	}
	kind := "interface.end"
	if err != nil {
		kind = "interface.error"
	}
	_, recordErr := recordData(recorder, kind, map[string]any{
		"interface": name, "cancelled": stopped, "drop_count_known": false,
		"diagnostic": strings.TrimSpace(diagnostic.String()), "error": errorText(err),
	}, nil, &start.Sequence)
	return errors.Join(err, recordErr)
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

var _ io.Writer = (*limitedBuffer)(nil)
