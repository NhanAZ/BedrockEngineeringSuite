package golemnet

import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/endpoint"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/authcache"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bds"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
)

const bdsTestPackID = "10000000-0000-4000-8000-000000000001"

// BDS requires an authenticated NetherNet identity even before game login.
type bdsTestNetherNet struct{ minecraft.NetherNet }

func (n bdsTestNetherNet) DialContextIdentity(ctx context.Context, address, token string, key *ecdsa.PrivateKey) (net.Conn, error) {
	n.Dialer.Identity = &nethernet.Identity{PrivateKey: key, Token: token, Domain: "https://authorization.franchise.minecraft-services.net/"}
	return n.DialContext(ctx, address)
}

// TestBDSNetwork exercises the real network client against an explicitly
// selected official BDS build. It never connects to a public server.
func TestBDSNetwork(t *testing.T) {
	if os.Getenv("BES_BDS_NETWORK_TEST") != "1" {
		t.Skip("set BES_BDS_NETWORK_TEST=1 and BES_BDS_TEST_CATALOG for the official BDS network test")
	}
	catalogPath := os.Getenv("BES_BDS_TEST_CATALOG")
	if catalogPath == "" {
		t.Fatal("BES_BDS_TEST_CATALOG is required")
	}
	store, err := authcache.NewAccountStore()
	if err != nil {
		t.Fatal("locate cached account failed")
	}
	account, err := store.Default()
	if err != nil || !account.Cached || account.CacheExpired(time.Now()) {
		t.Fatal("a current authorized default account is required")
	}
	tokens, err := authcache.NewWithOptions(account.TokenPath, io.Discard, authcache.Options{CachedOnly: true})
	if err != nil {
		t.Fatal("configure cached authentication failed")
	}
	// #nosec G703 -- The operator explicitly selects the local catalog.
	file, err := os.Open(catalogPath)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := bds.ReadCatalog(file)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("read catalog: %v, %v", err, closeErr)
	}
	profile := bedrockprofile.BundledProfile()
	build := catalog.Builds[0]
	parts := strings.Split(build.Version, ".")
	if len(parts) != 4 || strings.Join(parts[:3], ".") != profile.GameVersion ||
		build.Channel != bds.Stable || string(build.Platform) != runtime.GOOS {
		t.Fatalf("BDS %s %s %s does not match stable client profile %s (protocol %d) on %s",
			build.Version, build.Channel, build.Platform, profile.ID, profile.Protocol, runtime.GOOS)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	installation, err := bds.Install(ctx, t.TempDir(), build)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("BDS %s %s %s SHA-256 %s; client %s protocol %d",
		build.Version, build.Channel, build.Platform, installation.Receipt.SHA256, profile.ID, profile.Protocol)
	for _, withPack := range []bool{false, true} {
		t.Run(fmt.Sprintf("synthetic_pack=%t", withPack), func(t *testing.T) {
			instance, err := bds.CreateInstance(ctx, t.TempDir(), "network", installation.Directory)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("configured ports: IPv4=%d IPv6=%d", instance.IPv4Port, instance.IPv6Port)
			configureTestBDS(t, instance, withPack)
			process, err := bds.Start(ctx, instance.Directory)
			if err != nil {
				if tail, _, logErr := bds.LogTail(instance.Directory, 8192); logErr == nil {
					for _, line := range strings.Split(string(tail), "\n") {
						if strings.Contains(line, " ERROR]") {
							t.Logf("local BDS startup error: %s", line)
						}
					}
				}
				t.Fatal(err)
			}
			t.Cleanup(func() {
				stopCtx, stopCancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer stopCancel()
				if err := process.Stop(stopCtx); err != nil {
					t.Errorf("stop BDS: %v", err)
				}
			})
			var mu sync.Mutex
			packets := make(map[uint32]int)
			client, err := New(Config{
				Address:        "http://" + net.JoinHostPort("127.0.0.1", fmt.Sprint(instance.IPv4Port)),
				Transport:      "nethernet",
				Network:        bdsTestNetherNet{minecraft.NetherNet{Signaling: endpoint.NewClient()}},
				TokenSource:    tokens,
				ConnectTimeout: 60 * time.Second,
				ResourcePackObserver: func(_ context.Context, conn *minecraft.Conn, _ int) error {
					packs := conn.ResourcePacks()
					if !withPack && len(packs) != 0 || withPack && len(packs) != 1 {
						return fmt.Errorf("unexpected resource pack count %d", len(packs))
					}
					if withPack && (packs[0].UUID().String() != bdsTestPackID || packs[0].Version() != "1.0.0") {
						return fmt.Errorf("unexpected synthetic resource pack identity")
					}
					return nil
				},
				PacketObserver: func(_ *minecraft.Conn, _ int, header packet.Header, _ []byte, _, _ net.Addr) {
					switch header.PacketID {
					case packet.IDLogin, packet.IDPlayStatus, packet.IDResourcePacksInfo, packet.IDResourcePackClientResponse,
						packet.IDResourcePackStack, packet.IDStartGame, packet.IDResourcePackDataInfo, packet.IDResourcePackChunkData:
					default:
						return
					}
					mu.Lock()
					packets[header.PacketID]++
					mu.Unlock()
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()
			if err := client.Start(ctx); err != nil {
				if tail, _, logErr := bds.LogTail(instance.Directory, 16384); logErr == nil {
					for _, line := range strings.Split(string(tail), "\n") {
						if strings.Contains(line, "Accepting clients") || strings.Contains(line, " ERROR]") {
							t.Logf("local BDS network diagnostic: %s", line)
						}
					}
				}
				t.Fatalf("start Golem client: %v", err)
			}
			report := client.Snapshot()
			wantPacks := 0
			if withPack {
				wantPacks = 1
			}
			if !report.Spawned || report.ResourcePacks != wantPacks || !report.Authenticated {
				t.Fatalf("spawn=%t packs=%d authenticated=%t, want spawn, %d packs and authenticated identity",
					report.Spawned, report.ResourcePacks, report.Authenticated, wantPacks)
			}
			mu.Lock()
			defer mu.Unlock()
			required := []uint32{packet.IDLogin, packet.IDPlayStatus, packet.IDResourcePacksInfo, packet.IDResourcePackClientResponse, packet.IDResourcePackStack, packet.IDStartGame}
			if withPack {
				required = append(required, packet.IDResourcePackDataInfo, packet.IDResourcePackChunkData)
			}
			for _, id := range required {
				if packets[id] == 0 {
					t.Errorf("expected packet ID %d was not observed", id)
				}
			}
			t.Logf("spawn observed, packs=%d, login and pack negotiation packet counts=%v", report.ResourcePacks, packets)
		})
	}
}

func configureTestBDS(t *testing.T, instance bds.Instance, withPack bool) {
	t.Helper()
	// All paths are inside the fresh instance created by the test.
	server := filepath.Join(instance.Directory, "server")
	properties := filepath.Join(server, "server.properties")
	// #nosec G304 G703 -- Fixed file in a newly created test instance.
	data, err := os.ReadFile(properties)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	settings := map[string]string{"online-mode": "true", "allow-list": "false"}
	for i, line := range lines {
		key, _, found := strings.Cut(line, "=")
		if value, ok := settings[key]; found && ok {
			lines[i] = key + "=" + value
			delete(settings, key)
		}
	}
	for _, key := range []string{"online-mode", "allow-list"} {
		if value, ok := settings[key]; ok {
			lines = append(lines, key+"="+value)
		}
	}
	// #nosec G703 -- Fixed file in a newly created test instance.
	if err := os.WriteFile(properties, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	if !withPack {
		return
	}
	const manifest = `{"format_version":2,"header":{"name":"BES test","description":"Synthetic test pack","uuid":"10000000-0000-4000-8000-000000000001","version":[1,0,0],"min_engine_version":[1,20,0]},"modules":[{"type":"resources","uuid":"10000000-0000-4000-8000-000000000002","version":[1,0,0]}]}`
	packDir := filepath.Join(server, "resource_packs", "bes_test")
	// #nosec G703 -- Fixed directory in a newly created test instance.
	if err := os.MkdirAll(packDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// #nosec G703 -- Fixed manifest path in a newly created test instance.
	if err := os.WriteFile(filepath.Join(packDir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	// #nosec G703 -- Fixed world file in a newly created test instance.
	if err := os.WriteFile(filepath.Join(server, "worlds", "world", "world_resource_packs.json"),
		[]byte(`[{"pack_id":"`+bdsTestPackID+`","version":[1,0,0]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
}
