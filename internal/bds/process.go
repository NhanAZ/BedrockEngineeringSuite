package bds

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// LifecycleError identifies a failure without exposing server log contents.
type LifecycleError struct {
	Code string
	Err  error
}

func (e *LifecycleError) Error() string { return e.Code + ": " + e.Err.Error() }
func (e *LifecycleError) Unwrap() error { return e.Err }

func lifecycle(code string, err error) error { return &LifecycleError{Code: code, Err: err} }

// Process owns a single started BDS process. Stop is safe to call repeatedly.
type Process struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	inputGate chan struct{}
	stopping  chan struct{}
	done      chan struct{}
	stopDone  chan struct{}
	stopOnce  sync.Once
	waitErr   error
	stopErr   error
}

// GameTestCommand sends one GameTest command to this owned process. A write
// only confirms delivery to stdin. Read the log for the server's result.
func (p *Process) GameTestCommand(ctx context.Context, command string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(command) > 1024 || strings.IndexFunc(command, unicode.IsControl) >= 0 {
		return lifecycle("invalid_command", fmt.Errorf("expected one GameTest command up to 1024 bytes"))
	}
	parts := strings.Fields(command)
	if len(parts) < 2 || parts[0] != "gametest" {
		return lifecycle("invalid_command", fmt.Errorf("only gametest commands are supported"))
	}
	select {
	case p.inputGate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	case <-p.stopping:
		return lifecycle("not_running", fmt.Errorf("BDS process is stopping"))
	case <-p.done:
		return lifecycle("not_running", fmt.Errorf("BDS process has exited"))
	}
	select {
	case <-p.stopping:
		<-p.inputGate
		return lifecycle("not_running", fmt.Errorf("BDS process is stopping"))
	default:
	}
	if err := ctx.Err(); err != nil {
		<-p.inputGate
		return err
	}
	// A full pipe must not prevent cancellation or process shutdown. At most
	// one writer owns the pipe, even when callers cancel their requests.
	result := make(chan error, 1)
	go func() {
		defer func() { <-p.inputGate }()
		_, err := io.WriteString(p.stdin, command+"\n")
		result <- err
	}()
	select {
	case err := <-result:
		if err != nil {
			return lifecycle("command_failed", err)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-p.done:
		return lifecycle("not_running", fmt.Errorf("BDS process has exited"))
	}
}

// Start starts an isolated instance and waits for its startup message.
// The caller owns the returned process and must call Stop.
func Start(ctx context.Context, directory string) (*Process, error) {
	return start(ctx, directory, 30*time.Second, 10*time.Second, func(path string) *exec.Cmd {
		// The process lifetime is owned by Process.Stop, independently of the
		// startup context. The executable is fixed within the validated instance.
		// #nosec G204
		return exec.CommandContext(context.Background(), path)
	})
}

func start(ctx context.Context, directory string, startup, shutdown time.Duration, command func(string) *exec.Cmd) (*Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, lifecycle("cancelled", err)
	}
	instance, err := OpenInstance(directory)
	if err != nil {
		return nil, lifecycle("invalid_instance", err)
	}
	if runtime.GOARCH != "amd64" || runtime.GOOS != string(instance.Build.Platform) {
		return nil, lifecycle("unsupported_platform", fmt.Errorf("cannot run %s BDS on %s/%s", instance.Build.Platform, runtime.GOOS, runtime.GOARCH))
	}
	server := filepath.Join(instance.Directory, "server")
	if info, err := os.Lstat(server); err != nil || !info.IsDir() {
		return nil, lifecycle("invalid_instance", fmt.Errorf("invalid BDS server directory"))
	}
	executable := "bedrock_server"
	if instance.Build.Platform == Windows {
		executable += ".exe"
	}
	executable = filepath.Join(server, executable)
	if info, err := os.Lstat(executable); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, lifecycle("invalid_instance", fmt.Errorf("missing or invalid BDS executable"))
	}
	lockPath := filepath.Join(instance.Directory, ".running.lock")
	// #nosec G703 -- The fixed lock name is in the selected instance directory.
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, lifecycle("instance_locked", err)
	}
	release := func() { _ = lock.Close(); _ = os.Remove(lockPath) }
	if err := checkPorts(ctx, instance); err != nil {
		release()
		return nil, err
	}
	logDir := filepath.Join(instance.Directory, "logs")
	if info, err := os.Lstat(logDir); err != nil || !info.IsDir() {
		release()
		return nil, lifecycle("invalid_instance", fmt.Errorf("invalid BDS logs directory"))
	}
	logPath := filepath.Join(logDir, "server.log")
	if info, err := os.Lstat(logPath); err == nil && !info.Mode().IsRegular() || err != nil && !os.IsNotExist(err) {
		release()
		return nil, lifecycle("invalid_instance", fmt.Errorf("invalid BDS log file"))
	}
	// #nosec G703 -- The fixed log name is in the validated instance directory.
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		release()
		return nil, lifecycle("start_failed", err)
	}
	cmd := command(executable)
	cmd.Dir = server
	ready := make(chan struct{})
	output := &readyWriter{log: logFile, ready: ready}
	cmd.Stdout, cmd.Stderr = output, output
	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = logFile.Close()
		release()
		return nil, lifecycle("start_failed", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = logFile.Close()
		release()
		return nil, lifecycle("start_failed", err)
	}
	process := &Process{cmd: cmd, stdin: stdin, inputGate: make(chan struct{}, 1), stopping: make(chan struct{}),
		done: make(chan struct{}), stopDone: make(chan struct{})}
	go func() {
		process.waitErr = cmd.Wait()
		_ = logFile.Close()
		release()
		close(process.done)
	}()
	timer := time.NewTimer(startup)
	defer timer.Stop()
	select {
	case <-ready:
		select {
		case <-process.done:
			return nil, lifecycle("exited_before_ready", process.exitError())
		default:
			return process, nil
		}
	case <-process.done:
		return nil, lifecycle("exited_before_ready", process.exitError())
	case <-ctx.Done():
		_ = process.stop(context.Background(), shutdown)
		return nil, lifecycle("cancelled", ctx.Err())
	case <-timer.C:
		_ = process.stop(context.Background(), shutdown)
		return nil, lifecycle("startup_timeout", fmt.Errorf("readiness was not observed"))
	}
}

func (p *Process) exitError() error {
	if p.waitErr != nil {
		return p.waitErr
	}
	return fmt.Errorf("server exited")
}

// Stop requests a graceful shutdown, then kills the owned process if needed.
// Cancellation stops waiting while the bounded shutdown continues.
func (p *Process) Stop(ctx context.Context) error {
	return p.stop(ctx, 10*time.Second)
}

func (p *Process) stop(ctx context.Context, grace time.Duration) error {
	p.stopOnce.Do(func() {
		close(p.stopping)
		go func() {
			defer close(p.stopDone)
			select {
			case <-p.done:
				if p.waitErr != nil {
					p.stopErr = lifecycle("exit_failed", p.waitErr)
				}
				return
			default:
			}
			go func() {
				select {
				case p.inputGate <- struct{}{}:
					defer func() { <-p.inputGate }()
					_, _ = io.WriteString(p.stdin, "stop\n")
				case <-p.done:
				}
			}()
			timer := time.NewTimer(grace)
			defer timer.Stop()
			select {
			case <-p.done:
				if p.waitErr != nil {
					p.stopErr = lifecycle("exit_failed", p.waitErr)
				}
			case <-timer.C:
				err := p.cmd.Process.Kill()
				select {
				case <-p.done:
					p.stopErr = lifecycle("forced_termination", fmt.Errorf("graceful shutdown timed out"))
				case <-time.After(5 * time.Second):
					if err != nil {
						p.stopErr = lifecycle("stop_timeout", fmt.Errorf("kill: %w", err))
					} else {
						p.stopErr = lifecycle("stop_timeout", fmt.Errorf("process did not exit after kill"))
					}
				}
			}
		}()
	})
	select {
	case <-p.stopDone:
		return p.stopErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

type readyWriter struct {
	mu    sync.Mutex
	log   io.Writer
	ready chan struct{}
	tail  string
	once  sync.Once
}

func (w *readyWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.log.Write(data)
	text := w.tail + string(data[:n])
	if strings.Contains(text, "Server started.") {
		w.once.Do(func() { close(w.ready) })
	}
	w.tail = text[max(0, len(text)-len("Server started.")):]
	return n, err
}

// OpenInstance validates the local instance record and its directory identity.
func OpenInstance(directory string) (Instance, error) {
	var instance Instance
	if directory == "" {
		return instance, fmt.Errorf("BDS instance directory is required")
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return instance, err
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() {
		return instance, fmt.Errorf("invalid BDS instance directory")
	}
	if err := readRecord(filepath.Join(directory, "instance.json"), &instance); err != nil {
		return instance, err
	}
	if instance.Schema != instanceSchema || !instanceName.MatchString(instance.Name) ||
		instance.Name != filepath.Base(directory) || !validDigest(instance.ArchiveSHA256, 64) ||
		instance.IPv4Port < 1 || instance.IPv4Port > 65535 || instance.IPv6Port < 1 ||
		instance.IPv6Port > 65535 || instance.IPv4Port == instance.IPv6Port {
		return instance, fmt.Errorf("invalid BDS instance record")
	}
	if _, err := safeArchivePath(instance.Name); err != nil {
		return instance, err
	}
	if err := instance.Build.Validate(); err != nil {
		return instance, err
	}
	instance.Directory = directory
	return instance, nil
}

func checkPorts(ctx context.Context, instance Instance) error {
	server := filepath.Join(instance.Directory, "server")
	config, err := readProperties(filepath.Join(server, "server.properties"))
	if err != nil || config["server-port"] != strconv.Itoa(instance.IPv4Port) ||
		config["server-portv6"] != strconv.Itoa(instance.IPv6Port) || config["level-name"] != "world" {
		return lifecycle("invalid_instance", fmt.Errorf("BDS configuration differs from instance record"))
	}
	var listeners []io.Closer
	defer func() {
		for _, conn := range listeners {
			_ = conn.Close()
		}
	}()
	// NetherNet uses a TCP signaling listener at server-port. The port may
	// also be used by RakNet over UDP on older server builds.
	// #nosec G102 -- Match the BDS wildcard signaling listener.
	tcp, err := listenTCP(ctx, "tcp", net.JoinHostPort("::", strconv.Itoa(instance.IPv4Port)))
	if err != nil {
		return lifecycle("port_unavailable", fmt.Errorf("TCP signaling: %w", err))
	}
	listeners = append(listeners, tcp)
	for _, target := range []struct{ network, address string }{
		{"udp4", net.JoinHostPort("0.0.0.0", strconv.Itoa(instance.IPv4Port))},
		{"udp6", net.JoinHostPort("::", strconv.Itoa(instance.IPv6Port))},
	} {
		// #nosec G102 -- Match the BDS wildcard bind while checking availability.
		conn, err := listenUDP(ctx, target.network, target.address)
		if err != nil {
			return lifecycle("port_unavailable", err)
		}
		listeners = append(listeners, conn)
	}
	return nil
}

func readProperties(path string) (map[string]string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCatalogBytes {
		return nil, fmt.Errorf("invalid BDS properties")
	}
	// #nosec G304 -- The fixed properties path is in the validated instance.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(key, "#") {
			continue
		}
		key = strings.TrimSpace(key)
		if _, exists := values[key]; exists {
			return nil, fmt.Errorf("duplicate BDS property %s", key)
		}
		values[key] = strings.TrimSpace(value)
	}
	return values, nil
}

// LogTail returns at most maxBytes of the instance's local server log.
func LogTail(directory string, maxBytes int64) ([]byte, bool, error) {
	if maxBytes < 1 || maxBytes > 1<<20 {
		return nil, false, fmt.Errorf("log limit must be between 1 and 1048576 bytes")
	}
	instance, err := OpenInstance(directory)
	if err != nil {
		return nil, false, err
	}
	if info, err := os.Lstat(filepath.Join(instance.Directory, "logs")); err != nil || !info.IsDir() {
		return nil, false, fmt.Errorf("invalid BDS logs directory")
	}
	path := filepath.Join(instance.Directory, "logs", "server.log")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("invalid BDS log file")
	}
	// #nosec G304 -- The fixed log name is in the validated instance directory.
	file, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = file.Close() }()
	offset := max(int64(0), info.Size()-maxBytes)
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, false, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes))
	return data, offset > 0, err
}
