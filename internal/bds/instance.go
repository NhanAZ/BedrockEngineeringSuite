package bds

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const instanceSchema = "bedrock-engineering-suite.bds-instance.v1"

var instanceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// Instance describes one isolated server working directory. Ports are selected
// at creation and must be checked again when starting the server.
type Instance struct {
	Schema        string `json:"schema"`
	Name          string `json:"name"`
	Build         Build  `json:"build"`
	ArchiveSHA256 string `json:"archive_sha256"`
	IPv4Port      int    `json:"ipv4_port"`
	IPv6Port      int    `json:"ipv6_port"`
	Directory     string `json:"-"`
}

// CreateInstance extracts a verified installation archive into a new instance.
// Existing directories, worlds and configuration are never overwritten.
func CreateInstance(ctx context.Context, root, name, installation string) (Instance, error) {
	var result Instance
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if !instanceName.MatchString(name) {
		return result, fmt.Errorf("invalid BDS instance name")
	}
	if _, err := safeArchivePath(name); err != nil {
		return result, err
	}
	if root == "" {
		return result, fmt.Errorf("BDS instance root is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return result, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return result, err
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return result, fmt.Errorf("BDS instance root must be a directory")
	}
	lockPath := filepath.Join(root, ".create.lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return result, fmt.Errorf("lock BDS instance root: %w", err)
	}
	defer func() { _ = lock.Close(); _ = os.Remove(lockPath) }()
	used, err := instancePorts(root, name)
	if err != nil {
		return result, err
	}
	receipt, archive, err := verifyInstallation(installation)
	if err != nil {
		return result, err
	}
	// Keep the sockets open until publication. The process manager must still
	// check the ports immediately before starting BDS.
	v4, signaling, port4, err := allocateServerPort(ctx, used)
	if err != nil {
		return result, err
	}
	defer func() { _ = v4.Close() }()
	defer func() { _ = signaling.Close() }()
	used[port4] = true
	v6, port6, err := allocatePort(ctx, "udp6", "[::]:0", used)
	if err != nil {
		return result, err
	}
	defer func() { _ = v6.Close() }()
	stage, err := os.MkdirTemp(root, ".instance-")
	if err != nil {
		return result, err
	}
	defer func() {
		if stage != "" {
			_ = os.RemoveAll(stage)
		}
	}()
	server := filepath.Join(stage, "server")
	if err := os.Mkdir(server, 0o700); err != nil {
		return result, err
	}
	if err := extractArchive(archive, server, receipt.Build.Platform); err != nil {
		return result, fmt.Errorf("extract instance server: %w", err)
	}
	if err := configureInstance(server, name, port4, port6); err != nil {
		return result, err
	}
	for _, dir := range []string{filepath.Join(server, "worlds", "world"), filepath.Join(stage, "logs")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return result, err
		}
	}
	result = Instance{Schema: instanceSchema, Name: name, Build: receipt.Build,
		ArchiveSHA256: receipt.SHA256, IPv4Port: port4, IPv6Port: port6, Directory: filepath.Join(root, name)}
	body, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return Instance{}, err
	}
	if err := os.WriteFile(filepath.Join(stage, "instance.json"), append(body, '\n'), 0o600); err != nil {
		return Instance{}, err
	}
	if err := ctx.Err(); err != nil {
		return Instance{}, err
	}
	if err := os.Rename(stage, result.Directory); err != nil {
		return Instance{}, fmt.Errorf("publish BDS instance: %w", err)
	}
	stage = ""
	return result, nil
}

func instancePorts(root, name string) (map[int]bool, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	used := make(map[int]bool)
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), name) {
			return nil, fmt.Errorf("BDS instance already exists: %s", name)
		}
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(root, entry.Name(), "instance.json")
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid BDS instance record: %s", entry.Name())
		}
		var record Instance
		if err := readRecord(path, &record); err != nil || record.Schema != instanceSchema ||
			record.Name != entry.Name() || record.IPv4Port < 1 || record.IPv4Port > 65535 ||
			record.IPv6Port < 1 || record.IPv6Port > 65535 {
			return nil, fmt.Errorf("invalid BDS instance record: %s", entry.Name())
		}
		used[record.IPv4Port], used[record.IPv6Port] = true, true
	}
	return used, nil
}

func readRecord(path string, value any) error {
	// Records are bounded and expected to be regular files in the managed root.
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCatalogBytes {
		return fmt.Errorf("invalid BDS record")
	}
	// #nosec G304 -- The caller selects the managed installation or instance root.
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxCatalogBytes+1))
	if err != nil || len(data) > maxCatalogBytes {
		return fmt.Errorf("invalid BDS record size")
	}
	keys := json.NewDecoder(bytes.NewReader(data))
	if err := uniqueKeys(keys, 0); err != nil {
		return err
	}
	if _, err := keys.Token(); err != io.EOF {
		return fmt.Errorf("unexpected trailing BDS record")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func verifyInstallation(directory string) (Receipt, string, error) {
	var receipt Receipt
	if directory == "" {
		return receipt, "", fmt.Errorf("BDS installation directory is required")
	}
	if err := readRecord(filepath.Join(directory, "receipt.json"), &receipt); err != nil {
		return receipt, "", fmt.Errorf("read BDS installation receipt: %w", err)
	}
	if receipt.Schema != receiptSchema || !validDigest(receipt.SHA256, 64) {
		return receipt, "", fmt.Errorf("invalid BDS installation receipt")
	}
	if err := receipt.Build.Validate(); err != nil {
		return receipt, "", err
	}
	archive := filepath.Join(directory, "archive.zip")
	info, err := os.Lstat(archive)
	if err != nil || !info.Mode().IsRegular() || info.Size() != receipt.Build.ExpectedSize {
		return receipt, "", fmt.Errorf("invalid installed BDS archive")
	}
	// #nosec G304 -- The archive is a fixed name within the selected installation.
	file, err := os.Open(archive)
	if err != nil {
		return receipt, "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, io.LimitReader(file, receipt.Build.ExpectedSize+1)); err != nil {
		return receipt, "", err
	}
	if hex.EncodeToString(hash.Sum(nil)) != receipt.SHA256 ||
		receipt.Build.SourceSHA256 != "" && receipt.Build.SourceSHA256 != receipt.SHA256 {
		return receipt, "", fmt.Errorf("installed BDS archive checksum mismatch")
	}
	return receipt, archive, nil
}

func allocatePort(ctx context.Context, network, address string, used map[int]bool) (net.PacketConn, int, error) {
	for range 64 {
		// #nosec G102 -- BDS binds wildcard addresses. Check availability on the same boundary.
		conn, err := listenUDP(ctx, network, address)
		if err != nil {
			return nil, 0, fmt.Errorf("allocate BDS %s port: %w", network, err)
		}
		addr, ok := conn.LocalAddr().(*net.UDPAddr)
		if !ok {
			_ = conn.Close()
			return nil, 0, fmt.Errorf("unexpected BDS listener address")
		}
		port := addr.Port
		if !used[port] {
			return conn, port, nil
		}
		_ = conn.Close()
	}
	return nil, 0, fmt.Errorf("could not allocate an unused BDS %s port", network)
}

// BDS may use the server port for both RakNet UDP and NetherNet TCP signaling.
func allocateServerPort(ctx context.Context, used map[int]bool) (net.PacketConn, net.Listener, int, error) {
	for range 64 {
		udp, port, err := allocatePort(ctx, "udp4", "0.0.0.0:0", used)
		if err != nil {
			return nil, nil, 0, err
		}
		// #nosec G102 -- Match the BDS wildcard signaling listener.
		tcp, err := listenTCP(ctx, "tcp", net.JoinHostPort("::", strconv.Itoa(port)))
		if err == nil {
			return udp, tcp, port, nil
		}
		_ = udp.Close()
		used[port] = true
		if ctx.Err() != nil {
			return nil, nil, 0, ctx.Err()
		}
	}
	return nil, nil, 0, fmt.Errorf("could not allocate a BDS TCP signaling port")
}

func configureInstance(server, name string, port4, port6 int) error {
	path := filepath.Join(server, "server.properties")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCatalogBytes {
		return fmt.Errorf("missing or invalid BDS server.properties")
	}
	// #nosec G304 -- This fixed file is in the fresh instance staging directory.
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	values := map[string]string{"server-name": "bes-" + name, "level-name": "world",
		"server-port": strconv.Itoa(port4), "server-portv6": strconv.Itoa(port6)}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n"), "\n")
	for i, line := range lines {
		key, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if value, ok := values[key]; ok {
			lines[i] = key + "=" + value
			delete(values, key)
		} else if key == "server-name" || key == "level-name" || key == "server-port" || key == "server-portv6" {
			return fmt.Errorf("duplicate BDS setting %s", key)
		}
	}
	for _, key := range []string{"server-name", "level-name", "server-port", "server-portv6"} {
		if value, ok := values[key]; ok {
			lines = append(lines, key+"="+value)
		}
	}
	// #nosec G703 -- The fixed configuration path is in the fresh staging directory.
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}
