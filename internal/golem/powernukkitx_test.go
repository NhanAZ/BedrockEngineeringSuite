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

type javaAdapterTest struct {
	env, id, serverName, pluginName, configFile, eventPackage, revision string
	javaOptions, serverOptions                                          []string
}

// TestPinnedPowerNukkitXConformance runs a disposable local server only when
// the operator supplies the pinned server and built plugin.
func TestPinnedPowerNukkitXConformance(t *testing.T) {
	testPinnedJavaAdapter(t, javaAdapterTest{
		env: "BDP_GOLEM_TEST_PNX", id: "powernukkitx", serverName: "PowerNukkitX", pluginName: "GolemAgentPNX",
		configFile: "pnx.yml", eventPackage: "org.powernukkitx.event.player",
		revision:    "64b5204606ac803d2289c6b04a067c99c2fb0868",
		javaOptions: []string{"--enable-native-access=ALL-UNNAMED"},
	})
}

func TestPinnedCloudburstNukkitConformance(t *testing.T) {
	testPinnedJavaAdapter(t, javaAdapterTest{
		env: "BDP_GOLEM_TEST_NUKKIT", id: "cloudburst-nukkit", serverName: "Nukkit", pluginName: "GolemAgentNukkit",
		configFile: "server.properties", eventPackage: "cn.nukkit.event.player",
		revision:      "b8ab2390cd3864957acabdadbe5894ca76d25290",
		serverOptions: []string{"--language", "eng"},
	})
}

func TestPinnedNukkitMOTConformance(t *testing.T) {
	testPinnedJavaAdapter(t, javaAdapterTest{
		env: "BDP_GOLEM_TEST_NUKKIT_MOT", id: "nukkit-mot", serverName: "Nukkit MOT", pluginName: "GolemAgentNukkitMOT",
		configFile: "server.properties", eventPackage: "cn.nukkit.event.player",
		revision:      "9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2",
		serverOptions: []string{"--language", "eng"},
	})
}

func TestPinnedNukkitPetteriConformance(t *testing.T) {
	testPinnedJavaAdapter(t, javaAdapterTest{
		env: "BDP_GOLEM_TEST_NUKKIT_PETTERI", id: "nukkit-petteri", serverName: "Nukkit PetteriM1 Edition", pluginName: "GolemAgentNukkitPetteri",
		configFile: "server.properties", eventPackage: "cn.nukkit.event.player",
		revision:      "c8fce8753547291e6084352d12739a0719551b4a",
		serverOptions: []string{"--language", "eng"},
	})
}

func TestPinnedLumiConformance(t *testing.T) {
	testPinnedJavaAdapter(t, javaAdapterTest{
		env: "BDP_GOLEM_TEST_LUMI", id: "lumi", serverName: "Lumi", pluginName: "GolemAgentLumi",
		configFile: "settings.yml", eventPackage: "cn.nukkit.event.player",
		revision: "915d27295eb16793823b7fa36d278fa768b22168",
	})
}

func TestPinnedCloudburstConformance(t *testing.T) {
	testPinnedJavaAdapter(t, javaAdapterTest{
		env: "BDP_GOLEM_TEST_CLOUDBURST", id: "cloudburst", serverName: "Cloudburst", pluginName: "GolemAgentCloudburst",
		configFile: "server.properties", eventPackage: "org.cloudburstmc.api.event.player",
		revision: "1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9",
	})
}

func TestPinnedAllayConformance(t *testing.T) {
	testPinnedJavaAdapter(t, javaAdapterTest{
		env: "BDP_GOLEM_TEST_ALLAY", id: "allay", serverName: "Allay", pluginName: "GolemAgentAllay",
		configFile: "server-settings.yml", eventPackage: "org.allaymc.api.eventbus.event.entity",
		revision: "54744934c6be419cdb379778ad7fd231ef9a0f2d",
	})
}

func testPinnedJavaAdapter(t *testing.T, cfg javaAdapterTest) {
	t.Helper()
	server, plugin := os.Getenv(cfg.env+"_SERVER"), os.Getenv(cfg.env+"_PLUGIN")
	if server == "" && plugin == "" {
		t.Skipf("set %s_SERVER and %s_PLUGIN", cfg.env, cfg.env)
	}
	if server == "" || plugin == "" {
		t.Fatal("both server and plugin JARs are required")
	}
	java := os.Getenv(cfg.env + "_JAVA")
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
	if err := os.WriteFile(filepath.Join(root, "plugins", cfg.pluginName+".jar"), jar, 0o600); err != nil { // #nosec G703 -- disposable test directory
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
	if cfg.configFile == "server.properties" {
		config = fmt.Sprintf("server-ip=127.0.0.1\nserver-port=%d\nenable-query=false\nenable-rcon=false\nxbox-auth=true\nallow-nether=false\nallow-the-end=false\n", port)
	}
	if cfg.id == "allay" {
		config = fmt.Sprintf("generic-settings:\n  enable-gui: false\n  max-compute-thread-count: 2\nnetwork-settings:\n  ip: 127.0.0.1\n  port: %d\n  enablev6: false\n  network-thread-number: 1\n  transport:\n    nethernet:\n      enable: false\nworld-settings:\n  tick-dimension-in-parallel: true\nbstats-settings:\n  enable: false\n", port)
	}
	if cfg.id == "lumi" {
		config = fmt.Sprintf("general:\n  server-ip: 127.0.0.1\n  server-port: %d\n  server-udp-ports: \"%d\"\nnetwork:\n  xbox-auth: true\n  nethernet:\n    enabled: false\nbstats:\n  enable: false\n", port, port)
	}
	if err := os.WriteFile(filepath.Join(root, cfg.configFile), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg.id == "nukkit-mot" {
		settings := "network-settings:\n  nethernet:\n    enabled: false\nworld-settings:\n  nether: false\n  end: false\ndebug-settings:\n  bstats-metrics: false\n  automatic-bug-report: false\n"
		if err := os.WriteFile(filepath.Join(root, "nukkit-mot.yml"), []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Nukkit can use its own cached, publicly fetched discovery metadata when
	// the Java runtime cannot reach the service directly.
	if cfg.configFile == "server.properties" {
		if cache := os.Getenv(cfg.env + "_CACHE"); cache != "" {
			for _, name := range []string{"discovery-cache.json", "openid-cache.json"} {
				b, err := os.ReadFile(filepath.Join(cache, name)) // #nosec G703 -- operator-supplied public metadata cache
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, name), b, 0o600); err != nil { // #nosec G703 -- fixed names in disposable test directory
					t.Fatal(err)
				}
			}
		}
	}
	dataName := cfg.pluginName
	if cfg.id == "cloudburst" {
		dataName = "golem-agent"
	}
	data := filepath.Join(root, "plugins", dataName, "mailbox")
	start := func() (Ready, func()) {
		t.Helper()
		log, err := os.CreateTemp(root, "server-*.log")
		if err != nil {
			t.Fatal(err)
		}
		args := append([]string{"-Xmx1g"}, cfg.javaOptions...)
		if cfg.id == "cloudburst" || cfg.id == "allay" {
			launcher, err := filepath.Abs("../../integrations/golemagent-" + cfg.id + "/src/test/java/Headless.java")
			if err != nil {
				t.Fatal(err)
			}
			args = append(args, "--class-path", server, launcher, root)
		} else {
			args = append(args, "-jar", server)
			args = append(args, cfg.serverOptions...)
		}
		// #nosec G204 G702 -- explicit operator-supplied local test inputs
		cmd := exec.CommandContext(t.Context(), java, args...)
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
				if cfg.id == "cloudburst" {
					_ = stdin.Close()
				} else {
					_, _ = fmt.Fprintln(stdin, "stop")
				}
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
				if ready.Adapter.ID != cfg.id || ready.Adapter.Server.Name != cfg.serverName {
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
	if cfg.id == "allay" {
		ok("subscribe", "", map[string]any{"class": cfg.eventPackage + ".EntitySpawnEvent"})
		ok("subscribe", "", map[string]any{"class": cfg.eventPackage + ".EntityTeleportEvent"})
	} else {
		ok("subscribe", "", map[string]any{"class": cfg.eventPackage + ".PlayerJoinEvent"})
		ok("subscribe", "", map[string]any{"class": cfg.eventPackage + ".PlayerChatEvent"})
	}
	ok("spawn", "", map[string]any{"name": "ContractTest"})
	var state struct {
		Name    string `json:"name"`
		Online  bool   `json:"online"`
		Alive   bool   `json:"alive"`
		Spawned bool   `json:"spawned"`
	}
	if err := json.Unmarshal(ok("state", "ContractTest", nil), &state); err != nil || state.Name != "ContractTest" || state.Online != (cfg.id != "allay") || !state.Alive {
		t.Fatalf("state: %+v, %v", state, err)
	}
	if cfg.id == "allay" && !state.Spawned {
		t.Fatalf("Allay player entity was not spawned: %+v", state)
	}
	ok("position", "ContractTest", nil)
	if cfg.id != "allay" {
		ok("chat", "ContractTest", map[string]any{"message": "local conformance"})
	}
	ok("health", "ContractTest", map[string]any{"value": 15})
	ok("teleport", "ContractTest", map[string]any{"x": 10, "y": 80, "z": 10})
	if cfg.id == "allay" {
		var health float64
		if err := json.Unmarshal(ok("health", "ContractTest", nil), &health); err != nil || health != 15 {
			t.Fatalf("health: %v, %v", health, err)
		}
		var pos struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
			Z float64 `json:"z"`
		}
		// The world continues ticking after teleport, so gravity may lower Y.
		if err := json.Unmarshal(ok("position", "ContractTest", nil), &pos); err != nil || pos.X != 10 || pos.Y < 79 || pos.Y > 80 || pos.Z != 10 {
			t.Fatalf("position: %+v, %v", pos, err)
		}
		reply := call("chat", "ContractTest", map[string]any{"message": "local conformance"})
		if reply.OK || reply.Failure == nil || reply.Failure.Code != "unsupported_action" {
			t.Fatalf("unsupported chat: %+v", reply)
		}
	}
	var observed struct {
		Events []struct {
			Class    string `json:"class"`
			Sequence int    `json:"sequence"`
		} `json:"events"`
	}
	firstEvent, secondEvent := "PlayerJoinEvent", "PlayerChatEvent"
	if cfg.id == "allay" {
		firstEvent, secondEvent = "EntitySpawnEvent", "EntityTeleportEvent"
	}
	if err := json.Unmarshal(ok("events", "", nil), &observed); err != nil || len(observed.Events) < 2 ||
		!strings.HasSuffix(observed.Events[0].Class, firstEvent) || !strings.HasSuffix(observed.Events[1].Class, secondEvent) ||
		observed.Events[0].Sequence >= observed.Events[1].Sequence {
		t.Fatalf("events: %+v, %v", observed, err)
	}
	if cfg.id == "cloudburst" {
		// These names have the same Java hash code. Their sessions must stay independent.
		ok("spawn", "", map[string]any{"name": "Aa"})
		ok("spawn", "", map[string]any{"name": "BB"})
		ok("quit", "Aa", nil)
		ok("state", "BB", nil)
		ok("quit", "BB", nil)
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
	if revision != cfg.revision || sequence < 10 {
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
