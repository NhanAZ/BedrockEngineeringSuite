package proxy

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestConcurrentClientsTransferAndDisconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	type accepted struct {
		id   string
		conn *minecraft.Conn
	}
	ready := make(chan accepted, 8)
	serverErrors := make(chan error, 8)
	startServer := func() *minecraft.Listener {
		t.Helper()
		listener, err := (minecraft.ListenConfig{AuthenticationDisabled: true}).Listen("raknet", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = listener.Close() })
		go func() {
			for {
				raw, err := listener.Accept()
				if err != nil {
					return
				}
				conn, ok := raw.(*minecraft.Conn)
				if !ok {
					_ = raw.Close()
					serverErrors <- fmt.Errorf("unexpected upstream connection %T", raw)
					return
				}
				go func(conn *minecraft.Conn) {
					stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
					defer stop()
					defer func() { _ = conn.Close() }()
					if err := conn.StartGame(minecraft.GameData{WorldName: "Concurrent fixture", EntityUniqueID: 1, EntityRuntimeID: 1, SuppressGeneratedCreativeContent: true}); err != nil {
						if ctx.Err() == nil {
							serverErrors <- err
						}
						return
					}
					ready <- accepted{id: conn.IdentityData().Identity, conn: conn}
					for {
						p, err := conn.ReadPacket()
						if err != nil {
							return
						}
						if text, ok := p.(*packet.Text); ok {
							if err := conn.WritePacket(&packet.Text{TextType: packet.TextTypeRaw, Message: text.Message}); err != nil {
								return
							}
							_ = conn.Flush()
						}
					}
				}(conn)
			}
		}()
		return listener
	}
	first, second := startServer(), startServer()
	root := t.TempDir()
	recorder, err := capture.New(root, capture.Options{})
	if err != nil {
		t.Fatal(err)
	}
	output := newListeningAddressWriter()
	runner, err := New(Config{ListenAddress: "127.0.0.1:0", UpstreamAddress: first.Addr().String(),
		AllowUnauthenticatedClient: true, FollowTransfers: true, MaxClients: 3, Recorder: recorder, Output: output})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("proxy did not stop")
		}
		_ = recorder.Close("closed", nil)
	})
	var address string
	select {
	case address = <-output.address:
	case err := <-done:
		done <- err
		t.Fatalf("proxy stopped: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	ids := []string{"11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"}
	type dialResult struct {
		id   string
		conn *minecraft.Conn
		err  error
	}
	dial := func(id, addr string) (*minecraft.Conn, error) {
		conn, err := (minecraft.Dialer{IdentityData: login.IdentityData{Identity: id, DisplayName: "Fixture" + id[:1]}, ClientData: integrationClientData()}).DialContext(ctx, "raknet", addr)
		if err == nil {
			context.AfterFunc(ctx, func() { _ = conn.Close() })
			err = conn.DoSpawnContext(ctx)
			if err != nil {
				_ = conn.Close()
			}
		}
		return conn, err
	}
	results := make(chan dialResult, 2)
	for _, id := range ids {
		go func(id string) {
			conn, err := dial(id, address)
			results <- dialResult{id, conn, err}
		}(id)
	}
	clients := map[string]*minecraft.Conn{}
	for range ids {
		select {
		case result := <-results:
			if result.err != nil {
				t.Fatal(result.err)
			}
			clients[result.id] = result.conn
			defer func() { _ = result.conn.Close() }()
		case err := <-serverErrors:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	upstream := map[string]*minecraft.Conn{}
	for range ids {
		select {
		case player := <-ready:
			upstream[player.id] = player.conn
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	// A malformed physical client must not interrupt either active session.
	raw, err := minecraft.NewRakNet(nil).DialContext(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = raw.Write([]byte{0xff, 0x00, 0x01})
	time.Sleep(100 * time.Millisecond)
	_ = raw.Close()
	host, port, _ := net.SplitHostPort(second.Addr().String())
	p, _ := strconv.ParseUint(port, 10, 16)
	if err := upstream[ids[0]].WritePacket(&packet.Transfer{Address: host, Port: uint16(p)}); err != nil {
		t.Fatal(err)
	}
	_ = upstream[ids[0]].Flush()
	var transfer *packet.Transfer
	for transfer == nil {
		p, err := clients[ids[0]].ReadPacket()
		if err != nil {
			t.Fatal(err)
		}
		transfer, _ = p.(*packet.Transfer)
	}
	transferAddress := net.JoinHostPort(transfer.Address, strconv.Itoa(int(transfer.Port)))
	if transferAddress == address {
		t.Fatal("transfer did not use the isolated listener")
	}
	_ = clients[ids[0]].Close()
	reconnected, err := dial(ids[0], transferAddress)
	if err != nil {
		t.Fatal(fmt.Errorf("reconnect transfer: %w", err))
	}
	defer func() { _ = reconnected.Close() }()
	select {
	case player := <-ready:
		if player.id != ids[0] {
			t.Fatalf("transfer identity = %s", player.id)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_ = reconnected.Close()
	if err := clients[ids[1]].WritePacket(&packet.Text{TextType: packet.TextTypeRaw, Message: "still active"}); err != nil {
		t.Fatal(err)
	}
	_ = clients[ids[1]].Flush()
	for {
		p, err := clients[ids[1]].ReadPacket()
		if err != nil {
			t.Fatal(err)
		}
		if text, ok := p.(*packet.Text); ok && text.Message == "still active" {
			break
		}
	}
	// A different identity cannot take over another client's transfer route.
	if err := upstream[ids[1]].WritePacket(&packet.Transfer{Address: host, Port: uint16(p)}); err != nil {
		t.Fatal(err)
	}
	_ = upstream[ids[1]].Flush()
	transfer = nil
	for transfer == nil {
		p, err := clients[ids[1]].ReadPacket()
		if err != nil {
			t.Fatal(err)
		}
		transfer, _ = p.(*packet.Transfer)
	}
	_ = clients[ids[1]].Close()
	wrongAddress := net.JoinHostPort(transfer.Address, strconv.Itoa(int(transfer.Port)))
	if conn, err := dial("33333333-3333-3333-3333-333333333333", wrongAddress); err == nil {
		_ = conn.Close()
		t.Fatal("transfer accepted a different client identity")
	}
	cancel()
	select {
	case err := <-done:
		done <- err
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not stop proxy")
	}
	if err := recorder.Close("closed", nil); err != nil {
		t.Fatal(err)
	}
	spawned := map[string]map[int]bool{}
	if err := capture.ScanEvents(root, func(event capture.Event) error {
		if event.Kind == "session.spawned" {
			if spawned[event.SessionID] == nil {
				spawned[event.SessionID] = map[int]bool{}
			}
			spawned[event.SessionID][event.Hop] = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !spawned["session-1"][1] || !spawned["session-2"][1] ||
		!(spawned["session-1"][2] || spawned["session-2"][2]) {
		t.Fatalf("isolated spawn evidence = %v", spawned)
	}
}
