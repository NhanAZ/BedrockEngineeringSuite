package bds

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

const (
	maxManagedEntries   = 256
	maxManagedProcesses = 8
)

// InstalledBuild describes a local installation. The archive is verified again
// when an instance is created from it.
type InstalledBuild struct {
	ID     string `json:"id"`
	Build  Build  `json:"build"`
	SHA256 string `json:"sha256"`
}

// InstanceStatus distinguishes processes owned by this manager from locks
// left by another process or an interrupted session.
type InstanceStatus struct {
	Instance Instance `json:"instance"`
	State    string   `json:"state"`
}

// Manager owns processes within a dedicated local root. It never stops a
// process started by another manager or by an external program.
type Manager struct {
	root      string
	mu        sync.Mutex
	processes map[string]*Process
	closed    bool
}

// OwnsProcesses reports whether this manager has processes to stop or reap.
func (m *Manager) OwnsProcesses() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.processes) != 0
}

// NewManager selects an existing trusted root with builds and instances
// subdirectories. Tool inputs are names within this root, never arbitrary paths.
func NewManager(root string) (*Manager, error) {
	if root == "" {
		return nil, fmt.Errorf("BDS management root is required")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(absolute)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("BDS management root must be an existing directory")
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	return &Manager{root: absolute, processes: make(map[string]*Process)}, nil
}

func (m *Manager) subdir(name string, create bool) (string, error) {
	path := filepath.Join(m.root, name)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) && create {
		if err := os.Mkdir(path, 0o700); err != nil && !os.IsExist(err) {
			return "", err
		}
		info, err = os.Lstat(path)
	}
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("invalid BDS %s directory", name)
	}
	return path, nil
}

func managedEntries(directory string) ([]os.DirEntry, error) {
	if directory == "" {
		return nil, nil
	}
	// #nosec G703 -- Directory is a validated management subdirectory.
	file, err := os.Open(directory)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	entries, err := file.ReadDir(maxManagedEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) > maxManagedEntries {
		return nil, fmt.Errorf("BDS management directory exceeds %d entries", maxManagedEntries)
	}
	return entries, nil
}

func buildID(build Build) string {
	return build.Version + "-" + string(build.Channel) + "-" + string(build.Platform)
}

// ListBuilds reads installation receipts. Create verifies the selected
// archive's checksum before extracting it.
func (m *Manager) ListBuilds() ([]InstalledBuild, error) {
	root, err := m.subdir("builds", false)
	if err != nil {
		return nil, err
	}
	entries, err := managedEntries(root)
	if err != nil {
		return nil, err
	}
	builds := make([]InstalledBuild, 0)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !entry.IsDir() {
			return nil, fmt.Errorf("invalid BDS installation entry")
		}
		var receipt Receipt
		if err := readRecord(filepath.Join(root, entry.Name(), "receipt.json"), &receipt); err != nil {
			return nil, fmt.Errorf("read BDS installation: %w", err)
		}
		if receipt.Schema != receiptSchema || !validDigest(receipt.SHA256, 64) ||
			receipt.Build.Validate() != nil || buildID(receipt.Build) != entry.Name() {
			return nil, fmt.Errorf("invalid BDS installation receipt")
		}
		builds = append(builds, InstalledBuild{ID: entry.Name(), Build: receipt.Build, SHA256: receipt.SHA256})
	}
	sort.Slice(builds, func(i, j int) bool { return builds[i].ID < builds[j].ID })
	return builds, nil
}

// Create creates a fresh instance from a selected installed build.
func (m *Manager) Create(ctx context.Context, build, name string) (Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Instance{}, lifecycle("manager_closed", fmt.Errorf("BDS manager is closed"))
	}
	if !instanceName.MatchString(name) {
		return Instance{}, lifecycle("invalid_instance", fmt.Errorf("invalid BDS instance name"))
	}
	if _, err := safeArchivePath(name); err != nil {
		return Instance{}, lifecycle("invalid_instance", err)
	}
	if err := ctx.Err(); err != nil {
		return Instance{}, lifecycle("cancelled", err)
	}
	builds, err := m.ListBuilds()
	if err != nil {
		return Instance{}, err
	}
	found := false
	for _, installed := range builds {
		if installed.ID == build {
			found = true
			break
		}
	}
	if !found {
		return Instance{}, lifecycle("unknown_build", fmt.Errorf("select an installed BDS build"))
	}
	buildsRoot, err := m.subdir("builds", false)
	if err != nil {
		return Instance{}, err
	}
	instancesRoot, err := m.subdir("instances", true)
	if err != nil {
		return Instance{}, err
	}
	return CreateInstance(ctx, instancesRoot, name, filepath.Join(buildsRoot, build))
}

func (m *Manager) open(name string) (Instance, error) {
	if !instanceName.MatchString(name) {
		return Instance{}, lifecycle("invalid_instance", fmt.Errorf("invalid BDS instance name"))
	}
	root, err := m.subdir("instances", false)
	if err != nil || root == "" {
		return Instance{}, lifecycle("invalid_instance", fmt.Errorf("BDS instances directory is unavailable"))
	}
	instance, err := OpenInstance(filepath.Join(root, name))
	if err != nil {
		return Instance{}, lifecycle("invalid_instance", err)
	}
	return instance, nil
}

// ListInstances reports local instances and ownership of their process locks.
func (m *Manager) ListInstances() ([]InstanceStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	root, err := m.subdir("instances", false)
	if err != nil {
		return nil, err
	}
	entries, err := managedEntries(root)
	if err != nil {
		return nil, err
	}
	result := make([]InstanceStatus, 0)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		instance, err := m.open(entry.Name())
		if err != nil {
			return nil, err
		}
		state := "stopped"
		if process, ok := m.processes[strings.ToLower(instance.Name)]; ok {
			state = "running"
			select {
			case <-process.done:
				state = "exited"
			default:
			}
		} else if _, err := os.Lstat(filepath.Join(instance.Directory, ".running.lock")); err == nil {
			state = "locked"
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		result = append(result, InstanceStatus{Instance: instance, State: state})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Instance.Name < result[j].Instance.Name })
	return result, nil
}

// Start starts one instance and retains ownership until Stop or Close.
func (m *Manager) Start(ctx context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return lifecycle("manager_closed", fmt.Errorf("BDS manager is closed"))
	}
	instance, err := m.open(name)
	if err != nil {
		return err
	}
	key := strings.ToLower(instance.Name)
	if _, exists := m.processes[key]; exists {
		return lifecycle("instance_locked", fmt.Errorf("BDS instance is already managed"))
	}
	if len(m.processes) >= maxManagedProcesses {
		return lifecycle("process_limit", fmt.Errorf("BDS process limit reached"))
	}
	process, err := Start(ctx, instance.Directory)
	if err != nil {
		return err
	}
	m.processes[key] = process
	return nil
}

// GameTestCommand sends a command only to a process owned by this manager.
func (m *Manager) GameTestCommand(ctx context.Context, name, command string) error {
	m.mu.Lock()
	process, ok := m.processes[strings.ToLower(name)]
	m.mu.Unlock()
	if !ok {
		return lifecycle("not_owned", fmt.Errorf("BDS process is not owned by this manager"))
	}
	return process.GameTestCommand(ctx, command)
}

// Stop stops only a process started by this manager.
func (m *Manager) Stop(ctx context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strings.ToLower(name)
	process, ok := m.processes[key]
	if !ok {
		return lifecycle("not_owned", fmt.Errorf("BDS process is not owned by this manager"))
	}
	err := process.Stop(ctx)
	if ctx.Err() == nil {
		delete(m.processes, key)
	}
	return err
}

// LogTail reads a bounded log from an instance in the managed root.
func (m *Manager) LogTail(name string, maxBytes int64) ([]byte, bool, error) {
	instance, err := m.open(name)
	if err != nil {
		return nil, false, err
	}
	return LogTail(instance.Directory, maxBytes)
}

// Close prevents further starts and stops all processes owned by the manager.
func (m *Manager) Close(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	// Signal all owned servers before waiting for any one shutdown.
	results := make(chan error, len(m.processes))
	for _, process := range m.processes {
		go func() { results <- process.Stop(ctx) }()
	}
	var result error
	for range len(m.processes) {
		result = errors.Join(result, <-results)
	}
	if ctx.Err() == nil {
		clear(m.processes)
	}
	return result
}
