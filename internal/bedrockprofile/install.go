package bedrockprofile

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"time"
)

const maxRuntimeBytes = 1 << 30

// Install downloads only the selected platform artifact from a signed
// manifest. It stages and verifies the files before publishing the directory.
// The caller supplies a separately trusted publisher key and an HTTPS URL.
// Existing installations and active selections are never overwritten.
func Install(ctx context.Context, root, manifestURL, selection string, key ed25519.PublicKey, client *http.Client) (Resolved, error) {
	var result Resolved
	if root == "" {
		return result, fmt.Errorf("runtime root is required")
	}
	if selection == "" {
		return result, fmt.Errorf("%w: an explicit profile is required", ErrUnsupportedVersion)
	}
	if len(key) != ed25519.PublicKeySize {
		return result, fmt.Errorf("invalid publisher public key")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	source, err := fetchManifest(ctx, manifestURL, key, client)
	if err != nil {
		return result, err
	}
	u, httpClient, name, m := source.url, source.client, source.name, source.manifest
	catalog := Catalog{Schema: Schema, Profiles: m.Profiles, Runtimes: []Runtime{m.Runtime}}
	profile, err := selectProfile(catalog, selection)
	if err != nil {
		return result, err
	}
	artifact, err := platformArtifact(m.Runtime)
	if err != nil {
		return result, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return result, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return result, err
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return result, fmt.Errorf("runtime root must be a directory")
	}
	unlock, err := lockRuntimeRoot(root)
	if err != nil {
		return result, err
	}
	defer unlock()
	stage, err := os.MkdirTemp(root, ".stage-")
	if err != nil {
		return result, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	manifestPath := filepath.Join(stage, name)
	if err := os.WriteFile(manifestPath, source.data, 0o600); err != nil {
		return result, err
	}
	if err := os.WriteFile(manifestPath+".sig", source.signature, 0o600); err != nil {
		return result, err
	}
	dest := filepath.Join(root, m.Runtime.ID)
	if existing, err := os.Lstat(dest); err == nil {
		if !existing.IsDir() || existing.Mode()&os.ModeSymlink != 0 {
			return result, fmt.Errorf("runtime destination is not a directory")
		}
		return ResolveInstalled(catalog, profile.ID, map[string]string{m.Runtime.ID: filepath.Join(dest, name)}, key)
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	artifactURL := u.ResolveReference(&url.URL{Path: artifact.File})
	executable := filepath.Join(stage, artifact.File)
	if err := downloadArtifact(ctx, httpClient, artifactURL.String(), executable, artifact.Size); err != nil {
		return result, fmt.Errorf("download runtime artifact: %w", err)
	}
	if err := verifyArtifact(executable, artifact, m.SourceRevision); err != nil {
		return result, fmt.Errorf("verify runtime artifact: %w", err)
	}
	// #nosec G302 -- Only the owner may execute the verified suite binary.
	if err := os.Chmod(executable, 0o700); err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := preserveSelections(root, key); err != nil {
		return result, fmt.Errorf("preserve active profiles: %w", err)
	}
	if err := os.Rename(stage, dest); err != nil {
		return result, fmt.Errorf("publish runtime installation: %w", err)
	}
	return Resolved{Profile: profile, Runtime: m.Runtime, Artifact: artifact, Executable: filepath.Join(dest, artifact.File)}, nil
}

type manifestSource struct {
	url             *url.URL
	client          *http.Client
	name            string
	data, signature []byte
	manifest        Manifest
}

// InspectRemote verifies metadata without downloading or installing a binary.
func InspectRemote(ctx context.Context, manifestURL string, key ed25519.PublicKey, client *http.Client) (Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	source, err := fetchManifest(ctx, manifestURL, key, client)
	return source.manifest, err
}

func fetchManifest(ctx context.Context, manifestURL string, key ed25519.PublicKey, client *http.Client) (manifestSource, error) {
	var result manifestSource
	if len(key) != ed25519.PublicKeySize {
		return result, fmt.Errorf("invalid publisher public key")
	}
	u, err := url.Parse(manifestURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return result, fmt.Errorf("manifest URL must be an HTTPS URL without credentials, query or fragment")
	}
	name := path.Base(u.Path)
	if !safeFileName(name) || !safeFileName(name+".sig") {
		return result, fmt.Errorf("invalid manifest file name")
	}
	if client == nil {
		client = http.DefaultClient
	}
	httpClient := *client
	redirect := httpClient.CheckRedirect
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.URL.Scheme != "https" || req.URL.User != nil {
			return fmt.Errorf("unsafe or excessive runtime download redirect")
		}
		if redirect != nil {
			return redirect(req, via)
		}
		return nil
	}
	manifest, err := getSmall(ctx, &httpClient, u.String(), 1<<20)
	if err != nil {
		return result, fmt.Errorf("download runtime manifest: %w", err)
	}
	sigURL := *u
	sigURL.Path += ".sig"
	sigURL.RawPath = ""
	signature, err := getSmall(ctx, &httpClient, sigURL.String(), 256)
	if err != nil {
		return result, fmt.Errorf("download runtime signature: %w", err)
	}
	m, err := parseManifest(manifest, signature, name, key)
	if err != nil {
		return result, fmt.Errorf("verify runtime manifest: %w", err)
	}
	return manifestSource{url: u, client: &httpClient, name: name, data: manifest, signature: signature, manifest: m}, nil
}

func getSmall(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	resp, err := getDownload(ctx, client, address)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("download exceeds %d bytes", limit)
	}
	return data, nil
}

func getDownload(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
	return resp, nil
}

func downloadArtifact(ctx context.Context, client *http.Client, address, dest string, size int64) error {
	resp, err := getDownload(ctx, client, address)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength > size {
		return fmt.Errorf("download exceeds expected size")
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, io.LimitReader(resp.Body, size+1))
	if copyErr == nil && n == size {
		copyErr = f.Sync()
	}
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n != size {
		return fmt.Errorf("download size %d does not match expected size %d", n, size)
	}
	return nil
}
