package v1

import (
	"context"
	"errors"
	"testing"
	"time"

	session "github.com/NhanAZ/BedrockEngineeringSuite/api/session/v1"
	"github.com/sandertv/gophertunnel/minecraft"
)

type testGolem struct {
	started chan struct{}
	fail    error
}

func (g testGolem) Run(ctx context.Context) error {
	close(g.started)
	if g.fail != nil {
		return g.fail
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestListenerLifecycle(t *testing.T) {
	profile := session.Profiles()[0].ID
	if _, err := Listen(t.Context(), Options{ProfileID: "unknown", Address: "127.0.0.1:0"}); !errors.Is(err, ErrUnsupportedProfile) {
		t.Fatalf("profile: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	g := testGolem{started: make(chan struct{})}
	l, err := Listen(ctx, Options{ProfileID: profile, Address: "127.0.0.1:0", AllowOffline: true, ObservePackets: true, Golem: g})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	<-g.started
	server := make(chan error, 1)
	go func() {
		accepted, err := l.Accept(ctx)
		if err != nil {
			server <- err
			return
		}
		defer func() { _ = accepted.Close() }()
		if i := accepted.Identity(); i.DisplayName != "Fixture" || i.Authenticated || i.UUID == "" {
			server <- errors.New("invalid identity")
			return
		}
		err = accepted.Connection().StartGameContext(ctx, minecraft.GameData{WorldName: "Fixture", EntityUniqueID: 1, EntityRuntimeID: 1})
		server <- err
		<-ctx.Done()
	}()
	client, err := session.Connect(ctx, session.Options{ProfileID: profile, Target: session.Target{Address: l.Addr().String()}, Authentication: session.Authentication{OfflineName: "Fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if err := <-server; err != nil {
		t.Fatal(err)
	}
	o, err := l.Next(ctx)
	if err != nil || o.Sequence == 0 || len(o.Packet.Payload) == 0 {
		t.Fatalf("observation %+v: %v", o, err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.WaitGolem(ctx); err != nil {
		t.Fatal(err)
	}
	if !l.Stats().Closed {
		t.Fatal("listener remains open")
	}
	if _, err := l.Accept(ctx); !errors.Is(err, ErrClosed) {
		t.Fatalf("accept after close: %v", err)
	}
}

func TestGolemFailureStopsListener(t *testing.T) {
	failed := errors.New("synthetic failure")
	g := testGolem{started: make(chan struct{}), fail: failed}
	l, err := Listen(t.Context(), Options{ProfileID: session.Profiles()[0].ID, Address: "127.0.0.1:0", AllowOffline: true, Golem: g})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := l.Accept(ctx); !errors.Is(err, ErrGolemStopped) || !errors.Is(err, failed) {
		t.Fatalf("golem failure: %v", err)
	}
	if err := l.WaitGolem(ctx); !errors.Is(err, failed) {
		t.Fatalf("wait: %v", err)
	}
}
