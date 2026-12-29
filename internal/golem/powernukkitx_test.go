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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestPinnedPowerNukkitXConformance runs a disposable local server only when
// the operator supplies the pinned server and built plugin.
func TestPinnedPowerNukkitXConformance(t *testing.T) {
	server, plugin := os.Getenv("BDP_GOLEM_TEST_PNX_SERVER"), os.Getenv("BDP_GOLEM_TEST_PNX_PLUGIN")
	if server == "" && plugin == "" {
		t.Skip("set BDP_GOLEM_TEST_PNX_SERVER and BDP_GOLEM_TEST_PNX_PLUGIN")
	}
	if server == "" || plugin == "" {
		t.Fatal("both server and plugin JARs are required")
	}
	java := os.Getenv("BDP_GOLEM_TEST_PNX_JAVA")
	if java == "" {
		java = "java"
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	jar, err := os.ReadFile(plugin) // #nosec G703 -- explicit operator-supplied local test JAR
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugins", "GolemAgentPNX.jar"), jar, 0o600); err != nil { // #nosec G703 -- disposable test directory
		t.Fatal(err)
	}
	// Reserve an available loopback port and disable external signaling.
	var listenConfig net.ListenConfig
	listener, err := listenConfig.ListenPacket(t.Context(), "udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr, isUDP := listener.LocalAddr().(*net.UDPAddr)
	if !isUDP {
		t.Fatal("expected UDP address")
	}
	port := addr.Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf("settings:\n  ip: 127.0.0.1\n  port: %d\n  xboxAuth: true\nnetwork-settings:\n  enableQuery: false\n  nethernet:\n    signalingMode: plugin\n", port)
	if err := os.WriteFile(filepath.Join(root, "pnx.yml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "plugins", "GolemAgentPNX", "mailbox")
	start := func() (Ready, func()) {
		t.Helper()
		log, err := os.CreateTemp(root, "server-*.log")
		if err != nil {
			t.Fatal(err)
		}
		// #nosec G204 G702 -- explicit operator-supplied local test inputs
		cmd := exec.CommandContext(t.Context(), java, "-Xmx1g", "--enable-native-access=ALL-UNNAMED", "-jar", server)
		cmd.Dir, cmd.Stdout, cmd.Stderr = root, log, log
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
		stop := func() {
			once.Do(func() {
				_, _ = fmt.Fprintln(stdin, "stop")
				select {
				case <-done:
					if exitErr != nil {
						out, _ := os.ReadFile(log.Name())
						t.Errorf("server exit: %v\n%s", exitErr, tailBytes(out, 8192))
					}
				case <-time.After(30 * time.Second):
					_ = cmd.Process.Kill()
					<-done
					t.Error("server did not stop")
				}
				_ = log.Close()
			})
		}
		t.Cleanup(stop)
		deadline := time.Now().Add(120 * time.Second)
		for time.Now().Before(deadline) {
			if ready, err := ReadReady(data); err == nil && ready.Adapter != nil {
				if ready.Adapter.ID != "powernukkitx" || ready.Adapter.Server.Name != "PowerNukkitX" {
					t.Fatalf("unexpected adapter: %+v", ready.Adapter)
				}
				return ready, stop
			}
			select {
			case <-done:
				out, _ := os.ReadFile(log.Name())
				t.Fatalf("server exited: %v\n%s", exitErr, tailBytes(out, 8192))
			case <-time.After(100 * time.Millisecond):
			}
		}
		out, _ := os.ReadFile(log.Name())
		t.Fatalf("server readiness timeout\n%s", tailBytes(out, 8192))
		return Ready{}, stop
	}
	first, stop := start()
	call := func(op, player string, args map[string]any) Response {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		result, err := Call(ctx, data, Request{Op: op, Player: player, Args: args})
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return result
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
	ok("subscribe", "", map[string]any{"class": "org.powernukkitx.event.player.PlayerJoinEvent"})
	ok("subscribe", "", map[string]any{"class": "org.powernukkitx.event.player.PlayerChatEvent"})
	ok("spawn", "", map[string]any{"name": "ContractTest"})
	var state struct {
		Name   string `json:"name"`
		Online bool   `json:"online"`
		Alive  bool   `json:"alive"`
	}
	if err := json.Unmarshal(ok("state", "ContractTest", nil), &state); err != nil || state.Name != "ContractTest" || !state.Online || !state.Alive {
		t.Fatalf("state: %+v, %v", state, err)
	}
	ok("position", "ContractTest", nil)
	ok("chat", "ContractTest", map[string]any{"message": "local conformance"})
	ok("health", "ContractTest", map[string]any{"value": 15})
	ok("teleport", "ContractTest", map[string]any{"x": 10, "y": 80, "z": 10})
	var observed struct {
		Events []struct {
			Class    string `json:"class"`
			Sequence int    `json:"sequence"`
		} `json:"events"`
	}
	if err := json.Unmarshal(ok("events", "", nil), &observed); err != nil || len(observed.Events) < 2 ||
		!strings.HasSuffix(observed.Events[0].Class, "PlayerJoinEvent") || !strings.HasSuffix(observed.Events[1].Class, "PlayerChatEvent") ||
		observed.Events[0].Sequence >= observed.Events[1].Sequence {
		t.Fatalf("events: %+v, %v", observed, err)
	}
	for _, tc := range []struct{ op, code string }{{"missing", "unsupported_action"}, {"spawn", "invalid_argument"}} {
		reply := call(tc.op, "", nil)
		if reply.OK || reply.Failure == nil || reply.Failure.Code != tc.code {
			t.Fatalf("%s: %+v", tc.op, reply)
		}
	}
	// Claim a cancelled request without executing it.
	cancelID := uuid.NewString()
	cancelRequest := envelope{Schema: AdapterSchema, Boot: first.Boot, AdapterID: first.Adapter.ID, TransportID: cancelID,
		Deadline: time.Now().Add(time.Minute).UnixMilli(), Request: Request{ID: cancelID, Op: "spawn", Args: map[string]any{"name": "Cancelled"}}}
	cancelBytes, err := json.Marshal(cancelRequest)
	if err != nil {
		t.Fatal(err)
	}
	rootHandle, err := os.OpenRoot(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rootHandle.Close() }()
	malformedID := uuid.NewString()
	if err := atomicWrite(rootHandle, filepath.Join("requests", malformedID+".json"), []byte("{")); err != nil {
		t.Fatal(err)
	}
	malformedDeadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(malformedDeadline) {
		if _, err := os.Stat(filepath.Join(data, "requests", malformedID+".json.claimed")); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(data, "requests", malformedID+".json.claimed")); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(rootHandle, filepath.Join("requests", cancelID+".cancel"), []byte("cancelled")); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(rootHandle, filepath.Join("requests", cancelID+".json"), cancelBytes); err != nil {
		t.Fatal(err)
	}
	cancelDeadline := time.Now().Add(10 * time.Second)
	var cancelled Response
	for time.Now().Before(cancelDeadline) {
		if b, err := os.ReadFile(filepath.Join(data, "responses", cancelID+".json")); err == nil {
			if err := json.Unmarshal(b, &cancelled); err != nil {
				t.Fatal(err)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if cancelled.OK || cancelled.Failure == nil || cancelled.Failure.Code != "cancelled" {
		t.Fatalf("cancelled request: %+v", cancelled)
	}
	ok("quit", "ContractTest", nil)
	ok("reset", "", nil)
	stop()
	journal, err := os.Open(filepath.Join(data, "journal-"+first.Boot+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(journal)
	var sequence uint64
	var elapsed int64
	var revision string
	for scanner.Scan() {
		var row AdapterEvent
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		var ns int64
		if _, err := fmt.Sscan(row.ElapsedNano, &ns); err != nil || row.Sequence != sequence+1 || ns < elapsed || row.Boot != first.Boot {
			t.Fatalf("invalid journal row: %+v, %v", row, err)
		}
		sequence, elapsed = row.Sequence, ns
		if row.Kind == "ready" {
			var data struct {
				Revision string `json:"server_revision"`
			}
			if err := json.Unmarshal(row.Data, &data); err != nil {
				t.Fatal(err)
			}
			revision = data.Revision
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if err := journal.Close(); err != nil {
		t.Fatal(err)
	}
	if revision != "64b5204606ac803d2289c6b04a067c99c2fb0868" || sequence < 10 {
		t.Fatalf("journal revision %q or sequence %d", revision, sequence)
	}

	// An unprocessed request from the prior boot must never be executed.
	id := uuid.NewString()
	old := envelope{Schema: AdapterSchema, Boot: first.Boot, AdapterID: first.Adapter.ID, TransportID: id,
		Deadline: time.Now().Add(time.Minute).UnixMilli(), Request: Request{ID: id, Op: "spawn", Args: map[string]any{"name": "OldBoot"}}}
	bytes, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "requests", id+".json"), bytes, 0o600); err != nil {
		t.Fatal(err)
	}
	second, stopSecond := start()
	if second.Boot == first.Boot {
		t.Fatal("restart reused boot identity")
	}
	ok("list", "", nil)
	var replyBytes []byte
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		replyBytes, err = os.ReadFile(filepath.Join(data, "responses", id+".json"))
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	var reply Response
	if err := json.Unmarshal(replyBytes, &reply); err != nil || reply.OK || reply.Failure == nil || reply.Failure.Code != "identity_mismatch" {
		t.Fatalf("old boot: %+v, %v", reply, err)
	}
	stopSecond()
}

func tailBytes(data []byte, max int) []byte {
	if len(data) > max {
		return data[len(data)-max:]
	}
	return data
}
