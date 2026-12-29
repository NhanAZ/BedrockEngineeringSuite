package golem

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestPinnedEndstoneConformance uses a disposable authenticated BDS.
// It never changes the supplied server installation.
func TestPinnedEndstoneConformance(t *testing.T) {
	server, python := os.Getenv("BDP_GOLEM_TEST_ENDSTONE_SERVER"), os.Getenv("BDP_GOLEM_TEST_ENDSTONE_PYTHON")
	if server == "" && python == "" {
		t.Skip("set BDP_GOLEM_TEST_ENDSTONE_SERVER and BDP_GOLEM_TEST_ENDSTONE_PYTHON")
	}
	if runtime.GOOS != "windows" || server == "" || python == "" {
		t.Fatal("the Windows test requires both server and Python paths")
	}
	testDir, err := filepath.Abs("../../integrations/golemagent-endstone/tests")
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G204 G702 -- operator-supplied local test interpreter
	unit := exec.CommandContext(t.Context(), python, "-B", "-m", "unittest", "discover", "-s", testDir)
	if output, err := unit.CombinedOutput(); err != nil {
		t.Fatalf("Endstone synthetic action tests: %v\n%s", err, output)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "server")
	if err := os.CopyFS(dir, os.DirFS(server)); err != nil {
		t.Fatal(err)
	}
	port := func() int {
		t.Helper()
		var lc net.ListenConfig
		socket, err := lc.ListenPacket(t.Context(), "udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr, ok := socket.LocalAddr().(*net.UDPAddr)
		if err := socket.Close(); err != nil || !ok {
			t.Fatal("cannot reserve UDP port")
		}
		return addr.Port
	}
	// BDS does not expose a bind-address setting. Keep online authentication
	// enabled and use ephemeral ports for this short-lived fixture.
	v4, v6 := port(), port()
	properties := fmt.Sprintf("server-name=Golem conformance\nserver-port=%d\nserver-portv6=%d\nonline-mode=true\nallow-list=false\nenable-lan-visibility=false\n", v4, v6)
	for file, content := range map[string]string{
		"server.properties": properties,
		"allowlist.json":    "[]",
		"version.txt":       "26.71",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	launcher, err := filepath.Abs("../../integrations/golemagent-endstone/tests/launch.py")
	if err != nil {
		t.Fatal(err)
	}
	var data string
	var stop func()
	start := func() Ready {
		t.Helper()
		log, err := os.CreateTemp(root, "endstone-*.log")
		if err != nil {
			t.Fatal(err)
		}
		// #nosec G204 G702 -- operator-supplied local test interpreter
		cmd := exec.CommandContext(t.Context(), python, "-B", launcher, dir)
		cmd.Dir, cmd.Stdout, cmd.Stderr = dir, log, log
		cmd.Env = append(os.Environ(), "PYTHONNOUSERSITE=1", "PYTHONDONTWRITEBYTECODE=1")
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		var exitErr error
		go func() { exitErr = cmd.Wait(); close(done) }()
		var once sync.Once
		stop = func() {
			once.Do(func() {
				_, _ = fmt.Fprintln(stdin, "stop")
				select {
				case <-done:
					if exitErr != nil {
						out, _ := os.ReadFile(log.Name())
						t.Errorf("Endstone exit: %v\n%s", exitErr, tailBytes(out, 8192))
					}
				case <-time.After(30 * time.Second):
					// The launcher owns the BDS child as well as its Python process.
					killCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					// #nosec G204 G702 -- terminate only the process tree started above; PID is an integer
					_ = exec.CommandContext(killCtx, "taskkill", "/T", "/F", "/PID", fmt.Sprint(cmd.Process.Pid)).Run()
					cancel()
					<-done
					t.Error("Endstone did not stop")
				}
				_ = stdin.Close()
				_ = log.Close()
			})
		}
		t.Cleanup(stop)
		deadline := time.Now().Add(120 * time.Second)
		for time.Now().Before(deadline) {
			if data == "" {
				paths, _ := filepath.Glob(filepath.Join(dir, "plugins", "*", "mailbox", "ready.json"))
				if len(paths) == 1 {
					data = filepath.Dir(paths[0])
				}
			}
			if data != "" {
				if ready, err := ReadReady(data); err == nil {
					if ready.Adapter == nil || ready.Adapter.ID != "endstone" || ready.Adapter.Server.Name != "Endstone" {
						t.Fatalf("unexpected adapter: %+v", ready.Adapter)
					}
					return ready
				}
			}
			select {
			case <-done:
				out, _ := os.ReadFile(log.Name())
				t.Fatalf("Endstone exited: %v\n%s", exitErr, tailBytes(out, 8192))
			case <-time.After(100 * time.Millisecond):
			}
		}
		out, _ := os.ReadFile(log.Name())
		t.Fatalf("Endstone readiness timeout\n%s", tailBytes(out, 8192))
		return Ready{}
	}
	first := start()
	call := func(op, player string, args map[string]any) Response {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		reply, err := Call(ctx, data, Request{Op: op, Player: player, Args: args})
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return reply
	}
	ok := func(op, player string, args map[string]any) json.RawMessage {
		t.Helper()
		reply := call(op, player, args)
		if !reply.OK {
			t.Fatalf("%s: %+v", op, reply.Failure)
		}
		return reply.Result
	}
	ok("capabilities", "", nil)
	for _, event := range []string{"PlayerJoinEvent", "PlayerTeleportEvent", "PlayerQuitEvent"} {
		ok("subscribe", "", map[string]any{"class": event})
	}
	if reply := call("spawn", "", map[string]any{"name": "ContractTest"}); reply.OK || reply.Failure == nil || reply.Failure.Code != "unsupported_action" {
		t.Fatalf("spawn: %+v", reply)
	}
	if reply := call("state", "ContractTest", nil); reply.OK || reply.Failure == nil || reply.Failure.Code != "invalid_argument" {
		t.Fatalf("unknown player: %+v", reply)
	}
	ok("list", "", nil)
	ok("events", "", nil)
	transport := uuid.NewString()
	request := envelope{Schema: AdapterSchema, Boot: first.Boot, AdapterID: "endstone", TransportID: transport,
		Deadline: time.Now().Add(time.Minute).UnixMilli(), Request: Request{ID: transport, Op: "list"}}
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := os.OpenRoot(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = handle.Close() }()
	if err := atomicWrite(handle, filepath.Join("requests", transport+".cancel"), []byte("cancelled")); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(handle, filepath.Join("requests", transport+".json"), encoded); err != nil {
		t.Fatal(err)
	}
	var cancelled Response
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if bytes, err := os.ReadFile(filepath.Join(data, "responses", transport+".json")); err == nil {
			if err := json.Unmarshal(bytes, &cancelled); err != nil {
				t.Fatal(err)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if cancelled.OK || cancelled.Failure == nil || cancelled.Failure.Code != "cancelled" {
		t.Fatalf("cancelled request: %+v", cancelled)
	}
	stop()
	journal, err := os.Open(filepath.Join(data, "journal-"+first.Boot+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = journal.Close() }()
	scanner := bufio.NewScanner(journal)
	var sequence uint64
	for scanner.Scan() {
		var row AdapterEvent
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil || row.Sequence != sequence+1 || row.Boot != first.Boot {
			t.Fatalf("journal: %+v, %v", row, err)
		}
		sequence = row.Sequence
	}
	if err := scanner.Err(); err != nil || sequence < 10 {
		t.Fatalf("journal sequence %d: %v", sequence, err)
	}
	second := start()
	if second.Boot == first.Boot {
		t.Fatal("restart reused boot identity")
	}
	ok("list", "", nil)
	stop()
}
