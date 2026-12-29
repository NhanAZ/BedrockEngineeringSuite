package bds

import (
	"archive/zip"
	"context"
	"crypto/sha1" // #nosec G505 -- Legacy source checksums only.
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	receiptSchema            = "bedrock-engineering-suite.bds-installation.v1"
	maxExpandedBytes         = 2 << 30
	maxEntryBytes            = 512 << 20
	maxArchiveEntries        = 50000
	downloadChunkBytes int64 = 4 << 20
)

type Receipt struct {
	Schema string `json:"schema"`
	Build  Build  `json:"build"`
	SHA256 string `json:"sha256"`
}

type Installation struct {
	Directory string
	Receipt   Receipt
}

// Install downloads one validated build into a new cache directory. It never
// replaces an existing installation. Redirects are rejected before following.
func Install(ctx context.Context, cache string, build Build) (Installation, error) {
	client := &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return install(ctx, cache, build, client)
}

func install(ctx context.Context, cache string, build Build, client *http.Client) (Installation, error) {
	var result Installation
	if err := build.Validate(); err != nil {
		return result, err
	}
	if cache == "" {
		return result, fmt.Errorf("BDS cache directory is required")
	}
	root, err := filepath.Abs(cache)
	if err != nil {
		return result, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return result, fmt.Errorf("create BDS cache: %w", err)
	}
	name := build.Version + "-" + string(build.Channel) + "-" + string(build.Platform)
	final := filepath.Join(root, name)
	// Cooperating installers cannot publish the same build concurrently.
	lockPath := filepath.Join(root, "."+name+".lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return result, fmt.Errorf("lock BDS installation: %w", err)
	}
	defer func() { _ = lock.Close(); _ = os.Remove(lockPath) }()
	if _, err := os.Lstat(final); err == nil || !os.IsNotExist(err) {
		return result, fmt.Errorf("BDS installation already exists or cannot be inspected: %s", final)
	}
	stage, err := os.MkdirTemp(root, ".bds-install-")
	if err != nil {
		return result, fmt.Errorf("create BDS staging directory: %w", err)
	}
	// stage is a fresh directory created by MkdirTemp directly under root.
	defer func() {
		if stage != "" {
			_ = os.RemoveAll(stage)
		}
	}()
	archive := filepath.Join(stage, "archive.zip")
	digest, err := download(ctx, client, build, archive)
	if err != nil {
		return result, err
	}
	server := filepath.Join(stage, "server")
	if err := os.Mkdir(server, 0o700); err != nil {
		return result, err
	}
	if err := extractArchive(archive, server, build.Platform); err != nil {
		return result, fmt.Errorf("extract BDS archive: %w", err)
	}
	receipt := Receipt{Schema: receiptSchema, Build: build, SHA256: digest}
	body, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return result, err
	}
	if err := os.WriteFile(filepath.Join(stage, "receipt.json"), append(body, '\n'), 0o600); err != nil {
		return result, fmt.Errorf("write BDS receipt: %w", err)
	}
	if err := os.Rename(stage, final); err != nil {
		return result, fmt.Errorf("publish BDS installation: %w", err)
	}
	stage = ""
	return Installation{Directory: final, Receipt: receipt}, nil
}

func download(ctx context.Context, client *http.Client, build Build, destination string) (string, error) {
	file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	sha := sha256.New()
	legacy := sha1.New() // #nosec G401 -- SHA-1 is only compared with the legacy source checksum.
	output := io.MultiWriter(file, sha, legacy)
	var copied int64
	var etag string
	for copied < build.ExpectedSize {
		end := min(copied+downloadChunkBytes, build.ExpectedSize) - 1
		n, err := downloadRange(ctx, client, build, output, copied, end, &etag)
		if err != nil {
			_ = file.Close()
			return "", err
		}
		copied += n
	}
	closeErr := file.Close()
	if closeErr != nil {
		return "", fmt.Errorf("close BDS archive: %w", closeErr)
	}
	digest := hex.EncodeToString(sha.Sum(nil))
	if build.SourceSHA256 != "" && digest != build.SourceSHA256 ||
		build.SourceSHA1 != "" && hex.EncodeToString(legacy.Sum(nil)) != build.SourceSHA1 {
		return "", fmt.Errorf("BDS archive source checksum mismatch")
	}
	return digest, nil
}

// Request bounded ranges because large single responses can stall on some
// networks. Every response must describe the exact requested bytes.
func downloadRange(ctx context.Context, client *http.Client, build Build, out io.Writer, start, end int64, etag *string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, build.DownloadURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "BedrockEngineeringSuite/BDS-test-manager")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	if *etag != "" {
		req.Header.Set("If-Match", *etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("download BDS at %d: %w", start, err)
	}
	defer func() { _ = resp.Body.Close() }()
	size := end - start + 1
	switch resp.StatusCode {
	case http.StatusPartialContent:
		expected := fmt.Sprintf("bytes %d-%d/%d", start, end, build.ExpectedSize)
		if resp.Header.Get("Content-Range") != expected {
			return 0, fmt.Errorf("unexpected BDS content range at %d", start)
		}
		tag := resp.Header.Get("ETag")
		if start == 0 && tag != "" && !strings.HasPrefix(tag, "W/") {
			*etag = tag
		} else if *etag != "" && tag != *etag {
			return 0, fmt.Errorf("BDS archive changed during download")
		}
		if end+1 < build.ExpectedSize && *etag == "" && build.SourceSHA1 == "" && build.SourceSHA256 == "" {
			return 0, fmt.Errorf("multi-range BDS download needs a strong ETag or source checksum")
		}
	case http.StatusOK:
		if start != 0 {
			return 0, fmt.Errorf("BDS server ignored a subsequent range")
		}
		size = build.ExpectedSize
	default:
		return 0, fmt.Errorf("unexpected BDS response status: %d", resp.StatusCode)
	}
	if encoding := resp.Header.Get("Content-Encoding"); encoding != "" && encoding != "identity" {
		return 0, fmt.Errorf("unexpected BDS content encoding")
	}
	if resp.ContentLength >= 0 && resp.ContentLength != size {
		return 0, fmt.Errorf("unexpected BDS response length at %d", start)
	}
	n, err := io.Copy(out, io.LimitReader(resp.Body, size+1))
	if err != nil {
		return 0, fmt.Errorf("read BDS range at %d: %w", start, err)
	}
	if n != size {
		return 0, fmt.Errorf("read BDS range at %d: got %d of %d bytes", start, n, size)
	}
	return n, nil
}

func safeArchivePath(name string) (string, error) {
	if name == "" || !utf8.ValidString(name) || strings.ContainsAny(name, `\:<>"|?*`) || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("unsafe archive path %q", name)
	}
	name = strings.TrimSuffix(name, "/")
	if name == "" || path.Clean(name) != name || len(name) > 1024 {
		return "", fmt.Errorf("unsafe archive path %q", name)
	}
	parts := strings.Split(name, "/")
	if len(parts) > 64 {
		return "", fmt.Errorf("archive path exceeds depth limit")
	}
	for _, part := range parts {
		if part == "." || part == ".." || part == "" || strings.HasSuffix(part, ".") ||
			strings.HasSuffix(part, " ") || strings.IndexFunc(part, unicode.IsControl) >= 0 {
			return "", fmt.Errorf("unsafe archive path %q", name)
		}
		stem, _, _ := strings.Cut(strings.ToUpper(part), ".")
		if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" ||
			len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) &&
				stem[3] >= '1' && stem[3] <= '9' {
			return "", fmt.Errorf("reserved archive path %q", name)
		}
	}
	return name, nil
}

func extractArchive(archive, destination string, platform Platform) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	if len(reader.File) > maxArchiveEntries {
		return fmt.Errorf("too many archive entries")
	}
	type entry struct {
		name                string
		directory, explicit bool
	}
	seen := make(map[string]entry)
	var total uint64
	for _, file := range reader.File {
		name, err := safeArchivePath(file.Name)
		if err != nil {
			return err
		}
		mode := file.Mode()
		if !mode.IsRegular() && !mode.IsDir() {
			return fmt.Errorf("nonregular archive entry %q", file.Name)
		}
		parts := strings.Split(name, "/")
		for i := range parts {
			current := strings.Join(parts[:i+1], "/")
			directory := i < len(parts)-1 || mode.IsDir()
			key := strings.ToLower(current)
			if previous, ok := seen[key]; ok {
				if previous.name != current || previous.directory != directory || i == len(parts)-1 && previous.explicit {
					return fmt.Errorf("conflicting archive path %q", current)
				}
			}
			seen[key] = entry{current, directory, i == len(parts)-1 || seen[key].explicit}
		}
		if mode.IsDir() {
			if file.UncompressedSize64 != 0 {
				return fmt.Errorf("directory has data %q", name)
			}
			continue
		}
		if file.UncompressedSize64 > maxEntryBytes || total > maxExpandedBytes-file.UncompressedSize64 {
			return fmt.Errorf("expanded archive exceeds limit")
		}
		total += file.UncompressedSize64
	}
	executable := "bedrock_server"
	if platform == Windows {
		executable += ".exe"
	}
	if item, ok := seen[executable]; !ok || item.directory || item.name != executable {
		return fmt.Errorf("missing BDS executable %s", executable)
	}
	for _, file := range reader.File {
		name, _ := safeArchivePath(file.Name)
		// All names were checked above and destination is a fresh staging directory.
		target := filepath.Join(destination, filepath.FromSlash(name))
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		perm := os.FileMode(0o600)
		if name == executable || file.Mode()&0o111 != 0 {
			perm = 0o700
		}
		if err := extractFile(file, target, perm); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(file *zip.File, target string, perm os.FileMode) error {
	if file.UncompressedSize64 > maxEntryBytes {
		return fmt.Errorf("archive entry exceeds size limit")
	}
	size := int64(file.UncompressedSize64)
	in, err := file.Open()
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(in, size+1))
	closeErr := out.Close()
	if copyErr != nil {
		return fmt.Errorf("read archive entry %q: %w", file.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close archive entry %q: %w", file.Name, closeErr)
	}
	if n != size {
		return fmt.Errorf("invalid archive entry %q: got %d bytes, expected %d", file.Name, n, size)
	}
	return nil
}
