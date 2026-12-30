package golemnet

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
	"github.com/sandertv/gophertunnel/minecraft/resource"
)

// TestCINetworkFixture exercises the same Golem client against a local wire
// fixture with and without a synthetic pack. No account or external server is used.
func TestCINetworkFixture(t *testing.T) {
	for _, withPack := range []bool{false, true} {
		t.Run(fmt.Sprintf("pack=%t", withPack), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			const packID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
			config := minecraft.ListenConfig{AuthenticationDisabled: true}
			if withPack {
				pack, err := resource.Read(bytes.NewReader(golemURLResourcePackArchive(t, uuid.MustParse(packID), "1.0.0")))
				if err != nil {
					t.Fatal(err)
				}
				config.ResourcePacks = []*resource.Pack{pack}
			}
			listener, err := config.Listen("raknet", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = listener.Close() }()
			serverDone := make(chan error, 1)
			go func() {
				accepted, err := listener.Accept()
				if err != nil {
					serverDone <- err
					return
				}
				conn, ok := accepted.(*minecraft.Conn)
				if !ok {
					_ = accepted.Close()
					serverDone <- fmt.Errorf("unexpected connection %T", accepted)
					return
				}
				defer func() { _ = conn.Close() }()
				if err := conn.StartGameContext(ctx, minecraft.GameData{WorldName: "CI", EntityUniqueID: 1, EntityRuntimeID: 1}); err != nil {
					serverDone <- err
					return
				}
				if err := conn.WritePacket(&packet.Text{TextType: packet.TextTypeRaw, Message: "CI ready"}); err != nil {
					serverDone <- err
					return
				}
				if err := conn.Flush(); err != nil {
					serverDone <- err
					return
				}
				select {
				case <-conn.Context().Done():
					serverDone <- nil
				case <-ctx.Done():
					serverDone <- ctx.Err()
				}
			}()
			var mu sync.Mutex
			observed := make(map[uint32]int)
			client, err := New(Config{
				Address: listener.Addr().String(),
				PacketObserver: func(_ *minecraft.Conn, _ int, h packet.Header, _ []byte, _, _ net.Addr) {
					mu.Lock()
					observed[h.PacketID]++
					mu.Unlock()
				},
				ResourcePackObserver: func(_ context.Context, conn *minecraft.Conn, _ int) error {
					packs := conn.ResourcePacks()
					if !withPack && len(packs) != 0 || withPack && len(packs) != 1 {
						return fmt.Errorf("unexpected pack count %d", len(packs))
					}
					if withPack && (packs[0].UUID().String() != packID || packs[0].Version() != "1.0.0") {
						return fmt.Errorf("unexpected pack identity")
					}
					return nil
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()
			if err := client.Start(ctx); err != nil {
				t.Fatal(err)
			}
			for {
				event, err := client.NextEvent(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if event.Kind == "text" && event.Message == "CI ready" {
					break
				}
			}
			report := client.Snapshot()
			if !report.Spawned || len(report.Errors) != 0 || (withPack && report.ResourcePacks != 1) || (!withPack && report.ResourcePacks != 0) {
				t.Fatalf("unexpected spawn or pack count: %+v", report)
			}
			mu.Lock()
			required := []uint32{packet.IDLogin, packet.IDResourcePacksInfo, packet.IDResourcePackClientResponse, packet.IDResourcePackStack, packet.IDStartGame}
			if withPack {
				required = append(required, packet.IDResourcePackDataInfo, packet.IDResourcePackChunkData)
			}
			for _, id := range required {
				if observed[id] == 0 {
					t.Errorf("missing packet %d", id)
				}
			}
			mu.Unlock()
			if err := client.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-serverDone:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		})
	}
}
