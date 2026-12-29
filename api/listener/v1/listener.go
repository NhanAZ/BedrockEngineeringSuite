// Package v1 provides a versioned Bedrock listener for server integrations.
package v1

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	session "github.com/NhanAZ/BedrockEngineeringSuite/api/session/v1"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

var (
	ErrClosed             = errors.New("listener closed")
	ErrInvalidOptions     = errors.New("invalid listener options")
	ErrUnsupportedProfile = session.ErrUnsupportedProfile
	ErrGolemStopped       = errors.New("golem attachment stopped")
)

// Error identifies the stage of a listener failure. Causes may contain private data.
type Error struct {
	Stage string
	Cause error
}

func (e *Error) Error() string { return fmt.Sprintf("Bedrock listener %s: %v", e.Stage, e.Cause) }
func (e *Error) Unwrap() error { return e.Cause }

// GolemAttachment is an optional host-created server-side Golem agent.
// Run must stop when its context is cancelled. A Dragonfly agent implements it.
type GolemAttachment interface{ Run(context.Context) error }

// Options configures a listener. Authentication is enabled unless AllowOffline
// is explicitly set. Packet observations may contain credentials and private data.
type Options struct {
	ProfileID      string
	Address        string
	AllowOffline   bool
	MaximumPlayers int
	ObservePackets bool
	QueueSize      int
	Golem          GolemAttachment
}

// Identity is the identity reported after login. Offline identities are unverified.
type Identity struct {
	UUID, XUID, DisplayName string
	Authenticated           bool
}

// Observation is a post-transport packet copy, including login traffic.
// Endpoints may contain private addresses. Sequence gaps indicate queue loss.
type Observation struct {
	Sequence            uint64
	At                  time.Time
	Source, Destination string
	Packet              session.Packet
}

// Stats reports the observations delivered or lost by the listener.
type Stats struct {
	Profile                            session.Profile
	Closed                             bool
	Observed, Dropped, OmittedPayloads uint64
}

// Session represents an accepted connection. The host owns its game loop.
type Session struct{ conn *minecraft.Conn }

// Identity returns the login identity without exposing client device data.
func (s *Session) Identity() Identity {
	i := s.conn.IdentityData()
	return Identity{UUID: i.Identity, XUID: i.XUID, DisplayName: i.DisplayName, Authenticated: s.conn.Authenticated()}
}

// Connection provides the underlying server connection to the host's game loop.
// The caller must coordinate reads and writes and close the session when done.
func (s *Session) Connection() *minecraft.Conn { return s.conn }

// Close closes the accepted connection.
func (s *Session) Close() error { return s.conn.Close() }

type queued struct {
	observation Observation
	size        int
}

// Listener owns the network listener and all its accepted and pending sessions.
type Listener struct {
	native                       *minecraft.Listener
	accepted                     chan *Session
	observations                 chan queued
	done                         chan struct{}
	golemDone                    chan struct{}
	cancel                       context.CancelFunc
	once                         sync.Once
	mu                           sync.Mutex
	connections                  map[*minecraft.Conn]struct{}
	stats                        Stats
	queueBytes                   int
	terminal, closeErr, golemErr error
}

// Listen starts a RakNet listener for an exact bundled profile. The context
// controls its lifetime, including pending logins and the optional attachment.
func Listen(ctx context.Context, o Options) (*Listener, error) {
	invalid := func() error { return &Error{Stage: "validate", Cause: ErrInvalidOptions} }
	if ctx == nil || o.Address == "" || o.MaximumPlayers < 0 || o.MaximumPlayers > 10000 || o.QueueSize < 0 || o.QueueSize > 4096 {
		return nil, invalid()
	}
	if err := ctx.Err(); err != nil {
		return nil, &Error{Stage: "listen", Cause: err}
	}
	var profile session.Profile
	for _, p := range session.Profiles() {
		if p.ID == o.ProfileID {
			profile = p
			break
		}
	}
	if profile.ID == "" {
		return nil, &Error{Stage: "profile", Cause: ErrUnsupportedProfile}
	}
	capacity := o.QueueSize
	if capacity == 0 {
		capacity = 256
	}
	maximum := o.MaximumPlayers
	if maximum == 0 {
		maximum = 64
	}
	life, cancel := context.WithCancel(ctx)
	l := &Listener{accepted: make(chan *Session), observations: make(chan queued, capacity), done: make(chan struct{}),
		golemDone: make(chan struct{}), cancel: cancel, connections: make(map[*minecraft.Conn]struct{}), stats: Stats{Profile: profile}}
	cfg := minecraft.ListenConfig{AuthenticationDisabled: o.AllowOffline, MaximumPlayers: maximum,
		ConnectionFunc: l.track}
	if o.ObservePackets {
		cfg.PacketFunc = l.observe
	}
	native, err := cfg.Listen("raknet", o.Address)
	if err != nil {
		cancel()
		return nil, &Error{Stage: "listen", Cause: err}
	}
	l.native = native
	if o.Golem == nil {
		close(l.golemDone)
	} else {
		go func() {
			defer close(l.golemDone)
			err := o.Golem.Run(life)
			l.mu.Lock()
			l.golemErr = err
			l.mu.Unlock()
			if life.Err() == nil {
				l.stop(errors.Join(ErrGolemStopped, err))
			}
		}()
	}
	go l.accept()
	go func() {
		select {
		case <-life.Done():
			l.stop(life.Err())
		case <-l.done:
		}
	}()
	return l, nil
}

func (l *Listener) track(c *minecraft.Conn) {
	l.mu.Lock()
	if l.stats.Closed {
		l.mu.Unlock()
		_ = c.Close()
		return
	}
	l.connections[c] = struct{}{}
	l.mu.Unlock()
	go func() { <-c.Context().Done(); l.mu.Lock(); delete(l.connections, c); l.mu.Unlock() }()
}

func (l *Listener) accept() {
	for {
		c, err := l.native.Accept()
		if err != nil {
			l.stop(&Error{Stage: "accept", Cause: err})
			return
		}
		conn, ok := c.(*minecraft.Conn)
		if !ok {
			_ = c.Close()
			continue
		}
		select {
		case l.accepted <- &Session{conn: conn}:
		case <-l.done:
			_ = conn.Close()
			return
		}
	}
}

func (l *Listener) observe(h packet.Header, payload []byte, src, dst net.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stats.Closed {
		return
	}
	l.stats.Observed++
	p := session.Packet{ID: h.PacketID, SenderSubClient: h.SenderSubClient, TargetSubClient: h.TargetSubClient, PayloadBytes: len(payload)}
	if len(payload) > 4<<20 {
		p.PayloadOmitted = true
		l.stats.OmittedPayloads++
	}
	var source, destination string
	if src != nil {
		source = src.String()
	}
	if dst != nil {
		destination = dst.String()
	}
	size := len(source) + len(destination)
	if !p.PayloadOmitted {
		size += len(payload)
	}
	if size > (32<<20)-l.queueBytes || len(l.observations) == cap(l.observations) {
		l.stats.Dropped++
		return
	}
	if !p.PayloadOmitted {
		p.Payload = append([]byte(nil), payload...)
	}
	l.observations <- queued{Observation{Sequence: l.stats.Observed, At: time.Now().UTC(), Source: source, Destination: destination, Packet: p}, size}
	l.queueBytes += size
}

// Addr returns the bound network address.
func (l *Listener) Addr() net.Addr { return l.native.Addr() }

// Accept waits for a logged-in client. Cancelling this call leaves the listener open.
func (l *Listener) Accept(ctx context.Context) (*Session, error) {
	if ctx == nil {
		return nil, &Error{Stage: "accept", Cause: ErrInvalidOptions}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s := <-l.accepted:
		return s, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-l.done:
		return nil, l.err()
	}
}

// Next waits for an observation, draining queued observations after closure.
func (l *Listener) Next(ctx context.Context) (Observation, error) {
	if ctx == nil {
		return Observation{}, &Error{Stage: "observe", Cause: ErrInvalidOptions}
	}
	if err := ctx.Err(); err != nil {
		return Observation{}, err
	}
	var q queued
	select {
	case q = <-l.observations:
	case <-ctx.Done():
		return Observation{}, ctx.Err()
	case <-l.done:
		select {
		case q = <-l.observations:
		default:
			return Observation{}, l.err()
		}
	}
	l.mu.Lock()
	l.queueBytes -= q.size
	l.mu.Unlock()
	return q.observation, nil
}

// Stats reports queue loss and listener state.
func (l *Listener) Stats() Stats { l.mu.Lock(); defer l.mu.Unlock(); return l.stats }

func (l *Listener) err() error { l.mu.Lock(); defer l.mu.Unlock(); return l.terminal }

func (l *Listener) stop(cause error) {
	l.once.Do(func() {
		l.mu.Lock()
		l.stats.Closed, l.terminal = true, cause
		connections := make([]*minecraft.Conn, 0, len(l.connections))
		for c := range l.connections {
			connections = append(connections, c)
		}
		l.mu.Unlock()
		l.cancel()
		l.closeErr = l.native.Close()
		for _, c := range connections {
			_ = c.Close()
		}
		close(l.done)
	})
}

// Close stops the listener and closes its sessions. It is idempotent.
func (l *Listener) Close() error { l.stop(ErrClosed); return l.closeErr }

// WaitGolem waits for the optional attachment to stop. The host should call it
// before releasing resources used by the attachment.
func (l *Listener) WaitGolem(ctx context.Context) error {
	if ctx == nil {
		return &Error{Stage: "golem", Cause: ErrInvalidOptions}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.golemDone:
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.golemErr != nil && !errors.Is(l.golemErr, context.Canceled) {
			return &Error{Stage: "golem", Cause: l.golemErr}
		}
		return nil
	}
}
