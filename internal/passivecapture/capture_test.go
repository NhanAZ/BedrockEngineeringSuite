package passivecapture

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

// The test executable acts as a deterministic dumpcap process. No driver,
// privileges or network traffic are needed.
func TestMain(m *testing.M) {
	if mode := os.Getenv("BES_TEST_DUMPCAP"); mode != "" {
		if len(os.Args) == 3 && os.Args[1] == "-D" && os.Args[2] == "-M" {
			_, _ = fmt.Fprint(os.Stdout, `[{"eth0":{"friendly_name":"Ethernet","type":1}},{"rpcap://host/eth0":{}},{"any":{}},{"-":{}}]`)
			os.Exit(0)
		}
		if len(os.Args) != 11 || strings.Join(os.Args[1:], " ") != "-i eth0 -p -s 0 -F pcap -q -w -" {
			_, _ = fmt.Fprint(os.Stderr, "unexpected arguments")
			os.Exit(2)
		}
		if mode == "permission" {
			_, _ = fmt.Fprint(os.Stderr, "permission denied")
			os.Exit(1)
		}
		var stream bytes.Buffer
		stream.Write([]byte{0xd4, 0xc3, 0xb2, 0xa1, 2, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 4, 0, 1, 0, 0, 0})
		count := 1
		if mode == "rate" {
			count = 2500
		}
		for i := 0; i < count; i++ {
			var header [16]byte
			binary.LittleEndian.PutUint32(header[0:4], 1700000000)
			binary.LittleEndian.PutUint32(header[4:8], uint32(i))
			binary.LittleEndian.PutUint32(header[8:12], 3)
			binary.LittleEndian.PutUint32(header[12:16], 4)
			stream.Write(header[:])
			stream.Write([]byte{0x01, 0x02, 0x03})
		}
		_, _ = os.Stdout.Write(stream.Bytes())
		if mode == "loss" {
			_, _ = fmt.Fprint(os.Stderr, "interface disappeared")
			os.Exit(1)
		}
		if mode == "cancel" || mode == "rate" {
			// A partial next header exercises cancellation during a read.
			_, _ = os.Stdout.Write([]byte{1, 2})
			for {
				time.Sleep(time.Second)
			}
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func testBackend(t *testing.T, mode string) Backend {
	t.Helper()
	t.Setenv("BES_TEST_DUMPCAP", mode)
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestInterfaceSelection(t *testing.T) {
	b := testBackend(t, "permission")
	interfaces, err := b.Interfaces(context.Background())
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "eth0" || interfaces[0].FriendlyName != "Ethernet" {
		t.Fatalf("interfaces = %+v, %v", interfaces, err)
	}
	for _, name := range []string{"", "-", "any", "1", "rpcap://host/eth0", "/tmp/pipe", `\\.\pipe\test`, "eth0\n"} {
		if localInterface(name) {
			t.Errorf("accepted nonlocal interface %q", name)
		}
	}
	if _, err := Resolve("relative-dumpcap"); err == nil {
		t.Fatal("accepted relative executable")
	}
}

func TestBackendFailuresPreserveEvidence(t *testing.T) {
	for _, mode := range []string{"permission", "loss"} {
		t.Run(mode, func(t *testing.T) {
			b := testBackend(t, mode)
			root := filepath.Join(t.TempDir(), "capture")
			r, err := capture.New(root, capture.Options{})
			if err != nil {
				t.Fatal(err)
			}
			err = b.Capture(context.Background(), "eth0", r)
			if err == nil || !(strings.Contains(err.Error(), "permission denied") || strings.Contains(err.Error(), "interface disappeared")) {
				t.Fatalf("unexpected error %v", err)
			}
			if err := r.Close("failed", err); err != nil {
				t.Fatal(err)
			}
			var frames, failures int
			err = capture.ScanEvents(root, func(e capture.Event) error {
				switch e.Kind {
				case "interface.frame":
					frames++
				case "interface.error":
					failures++
				}
				return nil
			})
			if err != nil || failures != 1 || (mode == "loss" && frames != 1) || (mode == "permission" && frames != 0) {
				t.Fatalf("frames=%d failures=%d: %v", frames, failures, err)
			}
			if result, err := capture.Verify(root); err != nil || len(result.Issues) != 0 {
				t.Fatalf("verify: %+v, %v", result.Issues, err)
			}
		})
	}
}

func TestCancelAndHighRate(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		count uint64
	}{{"cancel", 1}, {"rate", 2500}} {
		t.Run(tc.mode, func(t *testing.T) {
			b := testBackend(t, tc.mode)
			root := filepath.Join(t.TempDir(), "capture")
			r, err := capture.New(root, capture.Options{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- b.Capture(ctx, "eth0", r) }()
			deadline := time.Now().Add(20 * time.Second)
			want := fmt.Sprintf(`"record":"%d"`, tc.count)
			for {
				data, readErr := os.ReadFile(filepath.Join(root, "events.jsonl"))
				if readErr != nil {
					t.Fatal(readErr)
				}
				if bytes.Contains(data, []byte(want)) {
					break
				}
				select {
				case err := <-done:
					t.Fatalf("capture ended before cancellation: %v", err)
				default:
				}
				if time.Now().After(deadline) {
					t.Fatal("timed out waiting for frames")
				}
				time.Sleep(10 * time.Millisecond)
			}
			cancel()
			select {
			case err := <-done:
				if err != nil && !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("capture did not stop")
			}
			if err := r.Close("closed", nil); err != nil {
				t.Fatal(err)
			}
			var frames uint64
			err = capture.ScanEvents(root, func(e capture.Event) error {
				if e.Kind != "interface.frame" {
					return nil
				}
				frames++
				var data frameData
				if err := json.Unmarshal(e.Data, &data); err != nil {
					return err
				}
				if !data.Truncated || data.CapturedLength != 3 || data.OriginalLength != 4 ||
					data.LinkType != 1 || data.Timestamp == nil || data.Timestamp.Exponent != 6 ||
					e.Blob == nil || e.ParentSequence == nil {
					return errors.New("incorrect frame metadata")
				}
				raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.Blob.Path)))
				if err != nil {
					return err
				}
				if !bytes.Equal(raw, []byte{1, 2, 3}) {
					return errors.New("incorrect frame bytes")
				}
				return nil
			})
			if err != nil || frames != tc.count {
				t.Fatalf("frames=%d, error=%v", frames, err)
			}
			result, err := capture.Verify(root)
			if err != nil || len(result.Issues) != 0 || result.Manifest.Counts.Truncated != tc.count {
				t.Fatalf("verification: %+v, %v", result, err)
			}
		})
	}
}
