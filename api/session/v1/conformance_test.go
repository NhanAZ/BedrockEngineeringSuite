package v1_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	listener "github.com/NhanAZ/BedrockEngineeringSuite/api/listener/v1"
	session "github.com/NhanAZ/BedrockEngineeringSuite/api/session/v1"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func splitFixtureAddress(address string) (string, uint16, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", 0, err
	}
	n, err := strconv.ParseUint(port, 10, 16)
	return host, uint16(n), err
}

// sendRawFixture writes synthetic application bytes to a disposable server.
func sendRawFixture(conn *minecraft.Conn, id uint32, payload []byte) error {
	var b bytes.Buffer
	h := packet.Header{PacketID: id}
	if err := h.Write(&b); err != nil {
		return err
	}
	_, _ = b.Write(payload)
	if _, err := conn.Write(b.Bytes()); err != nil {
		return err
	}
	return conn.Flush()
}

func TestPublicSessionsTransferAndRawEvidence(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	profile := session.Profiles()[0].ID
	open := func() *listener.Listener {
		l, err := listener.Listen(ctx, listener.Options{ProfileID: profile, Address: "127.0.0.1:0", AllowOffline: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
		return l
	}
	first, second := open(), open()
	results := make(chan error, 2)
	serve := func(l *listener.Listener, transfer bool) {
		accepted, err := l.Accept(ctx)
		if err != nil {
			results <- err
			return
		}
		defer func() { _ = accepted.Close() }()
		conn := accepted.Connection()
		if err := conn.StartGameContext(ctx, minecraft.GameData{WorldName: "Fixture", EntityUniqueID: 1, EntityRuntimeID: 1}); err != nil {
			results <- err
			return
		}
		if transfer {
			// Unknown ID and an incomplete Text payload remain observable even if
			// the decoder cannot produce a typed packet.
			if err := sendRawFixture(conn, 0x3fe, []byte{0x12, 0x34}); err != nil {
				results <- err
				return
			}
			if err := sendRawFixture(conn, packet.IDText, []byte{0xff}); err != nil {
				results <- err
				return
			}
			host, port, err := splitFixtureAddress(second.Addr().String())
			if err != nil {
				results <- err
				return
			}
			if err := conn.WritePacket(&packet.Transfer{Address: host, Port: port}); err != nil {
				results <- err
				return
			}
		} else {
			if err := conn.WritePacket(&packet.Text{TextType: packet.TextTypeRaw, Message: "fixture-ready"}); err != nil {
				results <- err
				return
			}
		}
		if err := conn.Flush(); err != nil {
			results <- err
			return
		}
		<-conn.Context().Done()
		results <- nil
	}
	go serve(first, true)
	go serve(second, false)
	client, err := session.Connect(ctx, session.Options{ProfileID: profile, Target: session.Target{Address: first.Addr().String()},
		Authentication: session.Authentication{OfflineName: "Fixture"}, ObservePackets: true, FollowTransfers: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	var unknown, malformed, transferred, ready bool
	for !ready {
		o, err := client.Next(ctx)
		if err != nil {
			t.Fatalf("observation: %v", err)
		}
		if p := o.Packet; p != nil && p.Direction == "server_to_client" {
			unknown = unknown || p.ID == 0x3fe && bytes.Equal(p.Payload, []byte{0x12, 0x34})
			malformed = malformed || p.ID == packet.IDText && bytes.Equal(p.Payload, []byte{0xff})
		}
		transferred = transferred || o.Transfer != nil && o.Transfer.Target == second.Addr().String()
		ready = o.Kind == "text" && o.Message == "fixture-ready" && o.Hop == 2
	}
	if !unknown || !malformed || !transferred {
		t.Fatalf("unknown=%t malformed=%t transfer=%t", unknown, malformed, transferred)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case err := <-results:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestPublicSessionCancellationAndTimeout(t *testing.T) {
	profile := session.Profiles()[0].ID
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := session.Connect(ctx, session.Options{ProfileID: profile, Target: session.Target{Address: "127.0.0.1:19132"}, Authentication: session.Authentication{OfflineName: "Fixture"}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	_, err = session.Connect(t.Context(), session.Options{ProfileID: "missing", Target: session.Target{Address: "127.0.0.1:19132"}, Authentication: session.Authentication{OfflineName: "Fixture"}})
	if !errors.Is(err, session.ErrUnsupportedProfile) {
		t.Fatalf("profile: %v", err)
	}
	deadline, stop := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer stop()
	_, err = session.Connect(deadline, session.Options{ProfileID: profile, Target: session.Target{Address: "127.0.0.1:1"}, Authentication: session.Authentication{OfflineName: "Fixture"}, ConnectTimeout: time.Second})
	if err == nil {
		t.Fatal("unexpected connection to unused local port")
	}
	var typed *session.Error
	if !errors.As(err, &typed) {
		t.Fatalf("untyped error: %v", err)
	}
}

func TestPublicSessionDisconnectAndLifetime(t *testing.T) {
	for _, cancelLifetime := range []bool{false, true} {
		name := "disconnect"
		if cancelLifetime {
			name = "cancel"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			life, stop := context.WithCancel(ctx)
			defer stop()
			profile := session.Profiles()[0].ID
			l, err := listener.Listen(ctx, listener.Options{ProfileID: profile, Address: "127.0.0.1:0", AllowOffline: true})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Close() }()
			release := make(chan struct{})
			started := make(chan error, 1)
			server := make(chan error, 1)
			go func() {
				s, err := l.Accept(ctx)
				if err != nil {
					started <- err
					server <- err
					return
				}
				defer func() { _ = s.Close() }()
				err = s.Connection().StartGameContext(ctx, minecraft.GameData{WorldName: "Fixture", EntityUniqueID: 1, EntityRuntimeID: 1})
				started <- err
				if err != nil {
					server <- err
					return
				}
				select {
				case <-release:
				case <-ctx.Done():
				}
				server <- nil
			}()
			c, err := session.Connect(life, session.Options{ProfileID: profile, Target: session.Target{Address: l.Addr().String()}, Authentication: session.Authentication{OfflineName: "Fixture"}})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = c.Close() }()
			// Connect can return before the server finishes its spawn handshake.
			// Wait for both sides before intentionally canceling or disconnecting.
			select {
			case err := <-started:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if cancelLifetime {
				stop()
			}
			close(release)
			for {
				_, err = c.Next(ctx)
				if err != nil {
					break
				}
			}
			if cancelLifetime && !errors.Is(err, context.Canceled) || !cancelLifetime && !errors.Is(err, session.ErrDisconnected) {
				t.Fatalf("terminal: %v", err)
			}
			select {
			case err := <-server:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		})
	}
}
