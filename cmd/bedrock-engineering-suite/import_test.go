package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/buildinfo"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/viewer"
	"github.com/klauspost/compress/s2"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const proxySample = `{"proxypass":1,"player":"PRIVATE","minecraftVersion":"example","protocolVersion":123,"start":"2026-01-02T00:00:00Z"}
{"direction":"client_bound","time":"2026-01-02T00:00:01.123456789Z","id":9,"name":"TextPacket","bytes":"CWFidA==","blocked":true,"observation":{"stage":"RECEIVED","sender":0,"target":0,"correlation":12},"packet":{"x":9007199254740993}}
{"direction":"client_bound","time":"2026-01-02T00:00:02Z","id":9,"name":"TextPacket","bytes":"CWFidA==","observation":{"stage":"ENCODED","sender":0,"target":0,"correlation":12,"rawForward":true}}
{"direction":"server_bound","time":"2026-01-02T00:00:02Z","id":10,"name":"Other","bytes":"CQ=="}
{"direction":"server_bound","time":"2026-01-02T00:00:02Z","id":10,"name":"Other"}`

func TestImportHelp(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"help", "import"}, {"import", "--help"}, {"import"}, {"import", "other", "src", "dst"}} {
		var out bytes.Buffer
		code := run(args, &out, &out)
		want := 0
		if args[0] == "import" && (len(args) != 2 || args[1] != "--help") {
			want = 2
		}
		if code != want || !strings.Contains(strings.Join(strings.Fields(out.String()), " "), "import (proxypass|pcap2|pcap|pcapng) INPUT NEW_DIRECTORY") {
			t.Fatalf("%v %d %s", args, code, &out)
		}
	}
}

func TestImportProxyPass(t *testing.T) {
	dir := t.TempDir()
	input, root := filepath.Join(dir, "file"), filepath.Join(dir, "capture")
	if err := os.WriteFile(input, []byte(proxySample), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"import", "proxypass", input, root}, &out, &diag); code != 0 || bytes.Contains(out.Bytes(), []byte("PRIVATE")) || !strings.Contains(out.String(), `"header_errors": 2`) {
		t.Fatalf("%d %s %s", code, &out, &diag)
	}
	if b := inspectOutput(t, root, 0, "--format", "raw", "--sequence", "1"); string(b) != proxySample {
		t.Fatal("source differs")
	}
	if b := inspectOutput(t, root, 0, "--format", "raw", "--sequence", "2", "--field", "/packet/x=9007199254740993", "--field", "/blocked=true"); string(b) != "abt" {
		t.Fatalf("%q", b)
	}
	paired := inspectOutput(t, root, 0, "--field", "/observation/correlation=12")
	if bytes.Count(paired, []byte("\n")) != 2 || !bytes.Contains(paired, []byte("rawForward")) {
		t.Fatal(string(paired))
	}
	var first capture.Event
	if err := json.Unmarshal(inspectOutput(t, root, 0, "--stage", "RECEIVED"), &first); err != nil || first.Direction != capture.DirectionServerToClient || first.ElapsedNano != 1123456789 || first.Channel != "proxypass.received" || first.Blob.Size != 3 {
		t.Fatal(first, err)
	}
	if b := inspectOutput(t, root, 0, "--sequence", "4", "--format", "raw"); !bytes.Equal(b, []byte{9}) {
		t.Fatal(b)
	}
	inspectOutput(t, root, 1, "--sequence", "5", "--format", "raw")
	v, err := viewer.Open(root, viewer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	v.Handler("test").ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test/api/traffic?stage=RECEIVED&packet_id=9", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"observations":1`) {
		t.Fatal(w.Body)
	}
	for _, cmd := range []string{"verify", "analyze", "explain"} {
		out.Reset()
		if code := run([]string{cmd, root}, &out, &diag); code != 0 || bytes.Contains(out.Bytes(), []byte("PRIVATE")) {
			t.Fatal(cmd, code, &diag)
		}
	}
	out.Reset()
	diag.Reset()
	if code := run([]string{"export", root, filepath.Join(dir, "saved.bdpcap")}, &out, &diag); code != 0 || !strings.Contains(out.String(), "contains_imported_source") || !strings.Contains(diag.String(), "entire imported file") {
		t.Fatal(code, &diag, &out)
	}
}

func TestImportClassicPCAP(t *testing.T) {
	// A little-endian PCAP with one four-byte link-layer frame.
	input, err := hex.DecodeString("d4c3b2a1020004000000000000000000ffff000001000000" +
		"01000000000000000400000004000000000102ff")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path, root := filepath.Join(dir, "input.pcap"), filepath.Join(dir, "capture")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"import", "pcap", path, root}, &out, &diag); code != 0 ||
		!strings.Contains(out.String(), `"packets": 1`) {
		t.Fatalf("import: %d, %s, %s", code, &out, &diag)
	}
	if got := inspectOutput(t, root, 0, "--sequence", "2", "--format", "raw"); !bytes.Equal(got, []byte{0, 1, 2, 0xff}) {
		t.Fatalf("frame bytes = %x", got)
	}
}

func TestImportPCAPNG(t *testing.T) {
	// Little-endian section, Ethernet interface and a timestamp-free simple packet.
	input, err := hex.DecodeString("0a0d0d0a1c0000004d3c2b1a01000000ffffffffffffffff1c000000" +
		"010000001400000001000000ffff000014000000" +
		"0300000014000000030000000102ff0014000000")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path, root := filepath.Join(dir, "input.pcapng"), filepath.Join(dir, "capture")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"import", "pcapng", path, root}, &out, &diag); code != 0 ||
		!strings.Contains(out.String(), `"packets": 1`) {
		t.Fatalf("import: %d, %s, %s", code, &out, &diag)
	}
	if got := inspectOutput(t, root, 0, "--sequence", "2", "--format", "raw"); !bytes.Equal(got, []byte{1, 2, 0xff}) {
		t.Fatalf("frame bytes = %x", got)
	}
}

func TestInspectImportedRakNetFrame(t *testing.T) {
	input, err := hex.DecodeString("d4c3b2a1020004000000000000000000ffff000001000000" +
		"01000000000000003200000032000000" +
		"0000000000000000000000000800" +
		"450000240000000040110000c0000201c6336402" +
		"4abc4abd001000008401000000000841")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path, root := filepath.Join(dir, "input.pcap"), filepath.Join(dir, "capture")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"import", "pcap", path, root}, &out, &diag); code != 0 {
		t.Fatalf("import: %d %s", code, &diag)
	}
	fields := inspectOutput(t, root, 0, "--format", "fields")
	for _, want := range []string{`"source_frame"`, `"record":"1"`, `"source_ip":"192.0.2.1"`,
		`"destination_port":19133`, `"path":"/RakNet/Frames/0/Payload"`, `"offset":49`} {
		if !bytes.Contains(fields, []byte(want)) {
			t.Fatalf("missing %s in %s", want, fields)
		}
	}
}

func TestImportBTCPWithExplicitProfile(t *testing.T) {
	profile := bedrockprofile.BundledProfile()
	oldCommit := buildinfo.Commit
	buildinfo.Commit = strings.Repeat("a", 40)
	t.Cleanup(func() { buildinfo.Commit = oldCommit })
	input := binary.LittleEndian.AppendUint32([]byte("BTCP"), 5)
	input = binary.LittleEndian.AppendUint64(input, 0)
	for _, raw := range [][]byte{{byte(packet.IDSetTime), 0xf6, 1}, {0xff, 7, 1}, {byte(packet.IDSetTime), 0x80}} {
		block := s2.EncodeSnappy(nil, raw)
		input = binary.LittleEndian.AppendUint32(input, 0xaaaaaaaa)
		// #nosec G115 -- the synthetic blocks are a few bytes long.
		input = binary.LittleEndian.AppendUint32(input, uint32(len(block)))
		input = append(input, 0)
		input = binary.LittleEndian.AppendUint64(input, 1000)
		input = append(input, block...)
		input = binary.LittleEndian.AppendUint32(input, 0xbbbbbbbb)
	}
	dir := t.TempDir()
	path, root := filepath.Join(dir, "input.btcp"), filepath.Join(dir, "capture")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"--bedrock-version=" + profile.ID, "import", "pcap2", path, root}, &out, &diag); code != 0 {
		t.Fatalf("import: %d %s %s", code, &out, &diag)
	}
	cursor, err := capture.OpenCursor(root)
	if err != nil {
		t.Fatal(err)
	}
	var events []capture.Event
	manifest, _, err := cursor.Scan(t.Context(), 0, func(e capture.Event) bool { events = append(events, e); return true })
	if closeErr := cursor.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil || len(events) != 7 || manifest.Options.Values["decode_profile_override"] != profile.ID ||
		manifest.Options.Values["decoder_revision"] != buildinfo.Commit {
		t.Fatalf("capture: %d %+v %v", len(events), manifest.Options.Values, err)
	}
	for i, kind := range []string{"packet.decoded", "packet.unknown", "packet.decode_error"} {
		e := events[2+i*2]
		if e.Kind != kind || e.ParentSequence == nil || *e.ParentSequence != events[1+i*2].Sequence ||
			events[1+i*2].Blob == nil {
			t.Fatalf("event %d: %+v", i, e)
		}
	}
	if !bytes.Contains(events[2].Data, []byte(`"Time":123`)) {
		t.Fatal(string(events[2].Data))
	}
	out.Reset()
	diag.Reset()
	if code := run([]string{"import", "pcap2", path, filepath.Join(dir, "raw")}, &out, &diag); code != 0 {
		t.Fatalf("default import: %d %s", code, &diag)
	}
	if strings.Contains(out.String(), `"decoded"`) {
		t.Fatal("default import decoded without an explicit profile")
	}
}

func TestProxyPassInvalidInput(t *testing.T) {
	for _, bad := range []string{proxySample + "\n{", strings.Replace(proxySample, `"proxypass":1`, `"proxypass":2`, 1), strings.Replace(proxySample, "CWFidA==", "...", 1), strings.Replace(proxySample, "client_bound", "unknown", 1), strings.Replace(proxySample, "ENCODED", "unknown", 1)} {
		dir := t.TempDir()
		input, root := filepath.Join(dir, "file"), filepath.Join(dir, "capture")
		if err := os.WriteFile(input, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if code := run([]string{"import", "proxypass", input, root}, &out, &out); code != 1 || strings.Contains(out.String(), "PRIVATE") {
			t.Fatal(code, &out)
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}
