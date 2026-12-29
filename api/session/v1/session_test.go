package v1

import (
	"context"
	"errors"
	"testing"
	"time"
)

type testAdapter struct {
	called bool
	err    error
}

func (*testAdapter) Profiles() []Profile {
	return []Profile{{ID: "test", GameVersion: "synthetic", Protocol: 1}}
}
func (a *testAdapter) Connect(context.Context, Options) (Session, error) {
	a.called = true
	return nil, a.err
}

func TestExactProfileAndOptions(t *testing.T) {
	a := &testAdapter{}
	valid := Options{ProfileID: "test", Target: Target{Address: "127.0.0.1:19132"}, Authentication: Authentication{OfflineName: "Tester"}}
	for _, mutate := range []func(*Options){
		func(o *Options) { o.ProfileID = "" }, func(o *Options) { o.ProfileID = "synthetic" },
		func(o *Options) { o.Target.Experience = "Other" }, func(o *Options) { o.Target.Address = "host:0" },
		func(o *Options) { o.Authentication.OfflineName = "" }, func(o *Options) { o.QueueSize = 4097 },
		func(o *Options) { o.ConnectTimeout = 31 * time.Minute },
	} {
		o := valid
		mutate(&o)
		if _, err := ConnectWith(context.Background(), a, o); err == nil || a.called {
			t.Fatalf("accepted %+v: %v", o, err)
		}
	}
	stop := errors.New("adapter failed")
	a.err = stop
	_, err := ConnectWith(context.Background(), a, valid)
	var typed *Error
	if !a.called || !errors.Is(err, stop) || !errors.As(err, &typed) || typed.Stage != "connect" {
		t.Fatalf("adapter error %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ConnectWith(ctx, a, valid); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if p := Profiles(); len(p) != 1 || p[0].ID == "" || p[0].Protocol == 0 {
		t.Fatalf("profiles: %+v", p)
	}
	if _, err := DefaultAdapter().Connect(context.Background(), valid); !errors.Is(err, ErrUnsupportedProfile) {
		t.Fatalf("native profile: %v", err)
	}
}

func TestObservationCopiesAndReportsLoss(t *testing.T) {
	s := &nativeSession{queue: make(chan queuedObservation, 1), done: make(chan struct{})}
	payload := []byte{1, 2, 3}
	s.emit(Observation{Kind: "packet", Packet: &Packet{Payload: payload, PayloadBytes: 3}})
	payload[0] = 9
	s.emit(Observation{Kind: "text", Message: "dropped"})
	o, err := s.Next(context.Background())
	if err != nil || o.Sequence != 1 || o.Packet.Payload[0] != 1 {
		t.Fatalf("observation %+v: %v", o, err)
	}
	if stats := s.Stats(); stats.Observed != 2 || stats.Dropped != 1 {
		t.Fatalf("stats %+v", stats)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}
