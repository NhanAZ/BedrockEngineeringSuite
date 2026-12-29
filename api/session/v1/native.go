package v1

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/experience"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/golemnet"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

type nativeAdapter struct{}

func (nativeAdapter) Profiles() []Profile {
	p := bedrockprofile.BundledProfile()
	return []Profile{{ID: p.ID, GameVersion: p.GameVersion, Protocol: p.Protocol}}
}

func (a nativeAdapter) Connect(ctx context.Context, o Options) (Session, error) {
	if err := validate(ctx, a.Profiles(), o); err != nil {
		return nil, err
	}
	selector := strings.TrimSpace(o.Target.Address)
	if name := strings.TrimSpace(o.Target.Experience); name != "" {
		selector = "experience:" + name
	}
	target, err := experience.Resolve(ctx, selector, o.Authentication.TokenSource, nil)
	if err != nil {
		return nil, &Error{Stage: "resolve", Cause: err}
	}
	identity := login.IdentityData{}
	if o.Authentication.TokenSource == nil {
		id, err := uuid.NewRandom()
		if err != nil {
			return nil, &Error{Stage: "identity", Cause: errors.Join(err, target.Close())}
		}
		identity = login.IdentityData{Identity: id.String(), DisplayName: strings.TrimSpace(o.Authentication.OfflineName)}
	}
	capacity := o.QueueSize
	if capacity == 0 {
		capacity = 256
	}
	s := &nativeSession{queue: make(chan queuedObservation, capacity), done: make(chan struct{}), target: target}
	s.stats.Profile = a.Profiles()[0]
	timeout := o.ConnectTimeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	config := golemnet.Config{Address: target.Address, Transport: target.Transport, Network: target.Network,
		TokenSource: target.TokenSource, Identity: identity, ConnectTimeout: timeout, FollowTransfers: o.FollowTransfers}
	if o.ObservePackets {
		config.PacketObserver = func(conn *minecraft.Conn, hop int, h packet.Header, payload []byte, src, dst net.Addr) {
			direction := "unknown"
			if sameAddress(src, conn.LocalAddr()) && sameAddress(dst, conn.RemoteAddr()) {
				direction = "client_to_server"
			}
			if sameAddress(src, conn.RemoteAddr()) && sameAddress(dst, conn.LocalAddr()) {
				direction = "server_to_client"
			}
			s.emit(Observation{Kind: "packet", At: time.Now().UTC(), Hop: hop, Packet: &Packet{ID: h.PacketID,
				SenderSubClient: h.SenderSubClient, TargetSubClient: h.TargetSubClient, Direction: direction,
				Payload: payload, PayloadBytes: len(payload)}})
		}
	}
	s.client, err = golemnet.New(config)
	if err != nil {
		return nil, &Error{Stage: "configure", Cause: errors.Join(err, target.Close())}
	}
	if err = s.client.Start(ctx); err != nil {
		return nil, &Error{Stage: "connect", Cause: errors.Join(err, s.client.Close(), target.Close())}
	}
	go s.events(ctx)
	go func() {
		select {
		case <-ctx.Done():
			_ = s.closeWith(ctx.Err())
		case <-s.done:
		}
	}()
	return s, nil
}

func sameAddress(a, b net.Addr) bool {
	return a != nil && b != nil && a.Network() == b.Network() && a.String() == b.String()
}

type queuedObservation struct {
	observation Observation
	size        int
}

type nativeSession struct {
	client     *golemnet.Client
	target     *experience.Target
	queue      chan queuedObservation
	done       chan struct{}
	mu         sync.Mutex
	stats      Stats
	queueBytes int
	terminal   error
	closeOnce  sync.Once
	closeErr   error
}

func (s *nativeSession) emit(o Observation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stats.Closed {
		return
	}
	s.stats.Observed++
	o.Sequence = s.stats.Observed
	size := len(o.Message)
	if o.Packet != nil {
		if len(o.Packet.Payload) > 4<<20 {
			o.Packet.Payload = nil
			o.Packet.PayloadOmitted = true
			s.stats.OmittedPayloads++
		}
		size += len(o.Packet.Payload)
	}
	if o.Form != nil {
		size += len(o.Form.Raw)
	}
	if o.Transfer != nil {
		size += len(o.Transfer.Target)
	}
	if size > (32<<20)-s.queueBytes || len(s.queue) == cap(s.queue) {
		s.stats.Dropped++
		return
	}
	o.Message = strings.Clone(o.Message)
	if o.Packet != nil {
		p := *o.Packet
		p.Payload = bytes.Clone(p.Payload)
		o.Packet = &p
	}
	if o.Form != nil {
		f := *o.Form
		f.Raw = bytes.Clone(f.Raw)
		o.Form = &f
	}
	if o.Transfer != nil {
		t := *o.Transfer
		t.Target = strings.Clone(t.Target)
		o.Transfer = &t
	}
	s.queue <- queuedObservation{o, size}
	s.queueBytes += size
}

func (s *nativeSession) events(ctx context.Context) {
	for {
		e, err := s.client.NextEvent(ctx)
		if err != nil {
			if ctx.Err() != nil {
				_ = s.closeWith(ctx.Err())
			} else {
				_ = s.closeWith(errors.Join(ErrDisconnected, err))
			}
			return
		}
		o := Observation{Kind: e.Kind, At: e.At, Hop: e.Hop, Message: e.Message}
		if e.Form != nil {
			o.Form = &Form{ID: e.Form.ID, Raw: e.Form.Raw}
		}
		if e.Transfer != nil {
			o.Transfer = &Transfer{Target: e.Transfer.Target, ReloadWorld: e.Transfer.ReloadWorld}
		}
		s.emit(o)
	}
}

func (s *nativeSession) Next(ctx context.Context) (Observation, error) {
	if ctx == nil {
		return Observation{}, &Error{Stage: "observe", Cause: ErrInvalidOptions}
	}
	if err := ctx.Err(); err != nil {
		return Observation{}, err
	}
	var q queuedObservation
	select {
	case q = <-s.queue:
	case <-ctx.Done():
		return Observation{}, ctx.Err()
	case <-s.done:
		select {
		case q = <-s.queue:
		default:
			s.mu.Lock()
			err := s.terminal
			s.mu.Unlock()
			return Observation{}, err
		}
	}
	s.mu.Lock()
	s.queueBytes -= q.size
	s.mu.Unlock()
	return q.observation, nil
}

func (s *nativeSession) Stats() Stats { s.mu.Lock(); defer s.mu.Unlock(); return s.stats }

func (s *nativeSession) closeWith(cause error) error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.stats.Closed = true
		s.terminal = cause
		s.mu.Unlock()
		s.closeErr = errors.Join(s.client.Close(), s.target.Close())
		close(s.done)
	})
	return s.closeErr
}

func (s *nativeSession) Close() error { return s.closeWith(ErrClosed) }
