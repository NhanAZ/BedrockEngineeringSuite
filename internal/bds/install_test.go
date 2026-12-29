package bds

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type archiveEntry struct {
	name string
	data string
	mode os.FileMode
}

func testArchive(t *testing.T, entries ...archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		header.SetMode(entry.mode)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type testTransport func(*http.Request) (*http.Response, error)

func (fn testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func archiveClient(data []byte, status int) *http.Client {
	return &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, ContentLength: int64(len(data)),
			Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header), Request: req}, nil
	})}
}

func TestInstallPublishesVerifiedBuildWithoutReplacing(t *testing.T) {
	data := testArchive(t, archiveEntry{"bedrock_server", "synthetic executable", 0o755},
		archiveEntry{"behavior_packs/example.json", "{}", 0o644})
	build := fixtureBuild(Linux, Stable)
	build.ExpectedSize = int64(len(data))
	sum := sha256.Sum256(data)
	build.Source = Source{Kind: "community_catalog", Revision: strings.Repeat("b", 40),
		URL: "https://raw.githubusercontent.com/Bedrock-OSS/BDS-Versions/" + strings.Repeat("b", 40) + "/linux/1.2.3.04.json"}
	build.SourceSHA256 = hex.EncodeToString(sum[:])
	cache := t.TempDir()
	installed, err := install(t.Context(), cache, build, archiveClient(data, http.StatusOK))
	if err != nil {
		t.Fatal(err)
	}
	if installed.Receipt.SHA256 != build.SourceSHA256 {
		t.Fatalf("bad receipt: %+v", installed.Receipt)
	}
	for path, want := range map[string][]byte{
		"archive.zip": data, "server/bedrock_server": []byte("synthetic executable"),
		"server/behavior_packs/example.json": []byte("{}"),
	} {
		got, err := os.ReadFile(filepath.Join(installed.Directory, filepath.FromSlash(path)))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: %v", path, err)
		}
	}
	body, err := os.ReadFile(filepath.Join(installed.Directory, "receipt.json"))
	var receipt Receipt
	if err != nil || json.Unmarshal(body, &receipt) != nil || receipt != installed.Receipt {
		t.Fatalf("receipt mismatch: %v", err)
	}
	if _, err := install(t.Context(), cache, build, archiveClient(data, http.StatusOK)); err == nil {
		t.Fatal("replaced existing installation")
	}
}

func TestInstallRejectsBadArchivesAndCleansStaging(t *testing.T) {
	for name, entries := range map[string][]archiveEntry{
		"traversal":               {{"../outside", "x", 0o644}},
		"absolute":                {{"/outside", "x", 0o644}},
		"backslash":               {{`dir\outside`, "x", 0o644}},
		"reserved":                {{"CON.txt", "x", 0o644}},
		"symlink":                 {{"bedrock_server", "target", os.ModeSymlink | 0o777}},
		"case collision":          {{"bedrock_server", "x", 0o644}, {"Bedrock_Server", "y", 0o644}},
		"duplicate":               {{"bedrock_server", "x", 0o644}, {"bedrock_server", "y", 0o644}},
		"file directory conflict": {{"bedrock_server", "x", 0o644}, {"bedrock_server/file", "y", 0o644}},
		"missing executable":      {{"other", "x", 0o644}},
	} {
		t.Run(name, func(t *testing.T) {
			data := testArchive(t, entries...)
			build := fixtureBuild(Linux, Stable)
			build.ExpectedSize = int64(len(data))
			cache := t.TempDir()
			if _, err := install(t.Context(), cache, build, archiveClient(data, http.StatusOK)); err == nil {
				t.Fatal("unsafe archive accepted")
			}
			children, err := os.ReadDir(cache)
			if err != nil || len(children) != 0 {
				t.Fatalf("staging not cleaned: %v %v", children, err)
			}
		})
	}
}

func TestInstallRejectsDownloadMismatch(t *testing.T) {
	data := testArchive(t, archiveEntry{"bedrock_server", "x", 0o755})
	for _, mode := range []string{"status", "size", "checksum"} {
		t.Run(mode, func(t *testing.T) {
			build := fixtureBuild(Linux, Stable)
			build.ExpectedSize = int64(len(data))
			status := http.StatusOK
			switch mode {
			case "status":
				status = http.StatusFound
			case "size":
				build.ExpectedSize++
			case "checksum":
				build.Source = Source{Kind: "community_catalog", Revision: strings.Repeat("b", 40),
					URL: "https://raw.githubusercontent.com/Bedrock-OSS/BDS-Versions/" + strings.Repeat("b", 40) + "/linux/1.2.3.04.json"}
				build.SourceSHA1 = strings.Repeat("0", 40)
			}
			cache := t.TempDir()
			if _, err := install(context.Background(), cache, build, archiveClient(data, status)); err == nil {
				t.Fatal("bad download accepted")
			}
			if children, err := os.ReadDir(cache); err != nil || len(children) != 0 {
				t.Fatalf("staging not cleaned: %v %v", children, err)
			}
		})
	}
}

func TestDownloadChecksRangeAndEntityTag(t *testing.T) {
	data := bytes.Repeat([]byte{0x42}, int(downloadChunkBytes)+7)
	build := fixtureBuild(Linux, Stable)
	build.ExpectedSize = int64(len(data))
	for _, change := range []bool{false, true} {
		t.Run(fmt.Sprint("changed=", change), func(t *testing.T) {
			client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
				var start, end int64
				if _, err := fmt.Sscanf(req.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
					t.Fatal(err)
				}
				if start > 0 && req.Header.Get("If-Match") != `"first"` {
					t.Fatal("missing entity tag condition")
				}
				header := make(http.Header)
				header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
				header.Set("ETag", `"first"`)
				if change && start > 0 {
					header.Set("ETag", `"changed"`)
				}
				return &http.Response{StatusCode: http.StatusPartialContent, Header: header,
					ContentLength: end - start + 1, Body: io.NopCloser(bytes.NewReader(data[start : end+1])), Request: req}, nil
			})}
			destination := filepath.Join(t.TempDir(), "archive.zip")
			digest, err := download(t.Context(), client, build, destination)
			if change {
				if err == nil {
					t.Fatal("changed entity tag accepted")
				}
				return
			}
			sum := sha256.Sum256(data)
			if err != nil || digest != hex.EncodeToString(sum[:]) {
				t.Fatalf("download: %s, %v", digest, err)
			}
		})
	}
}

// Set BES_BDS_TEST_CATALOG to an independently verified local catalog to
// exercise one official download. The downloaded server is never executed.
func TestInstallOfficialBuild(t *testing.T) {
	catalogPath := os.Getenv("BES_BDS_TEST_CATALOG")
	if catalogPath == "" {
		t.Skip("set BES_BDS_TEST_CATALOG to run the official download check")
	}
	// #nosec G703 -- The operator explicitly selects a local test catalog.
	file, err := os.Open(catalogPath)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := ReadCatalog(file)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("read catalog: %v, %v", err, closeErr)
	}
	build := catalog.Builds[0]
	installation, err := Install(t.Context(), t.TempDir(), build)
	if err != nil {
		t.Fatal(err)
	}
	if !validDigest(installation.Receipt.SHA256, 64) {
		t.Fatal("missing local SHA-256")
	}
	t.Logf("installed %s %s %s, SHA-256 %s", build.Version, build.Channel, build.Platform, installation.Receipt.SHA256)
	if os.Getenv("BES_BDS_TEST_INSTANCE") == "1" {
		instance, err := CreateInstance(t.Context(), t.TempDir(), "official", installation.Directory)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("created isolated instance with UDP ports %d and %d", instance.IPv4Port, instance.IPv6Port)
		if os.Getenv("BES_BDS_TEST_PROCESS") == "1" {
			process, err := Start(t.Context(), instance.Directory)
			if err != nil {
				t.Fatal(err)
			}
			if err := process.Stop(t.Context()); err != nil {
				t.Fatal(err)
			}
			t.Log("official BDS reached readiness and stopped")
		}
	}
}
