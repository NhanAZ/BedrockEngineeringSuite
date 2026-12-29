// Package v1 provides versioned, observable Bedrock client sessions.
// The host owns authentication sources and any persisted observations.
package v1

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

var (
	ErrInvalidOptions     = errors.New("invalid session options")
	ErrUnsupportedProfile = errors.New("unsupported Bedrock profile")
	ErrClosed             = errors.New("session closed")
	ErrDisconnected       = errors.New("session disconnected")
)

// Error identifies the stage of a failed session operation. Its cause may
// contain private server or account information.
type Error struct {
	Stage string
	Cause error
}

func (e *Error) Error() string { return fmt.Sprintf("Bedrock session %s: %v", e.Stage, e.Cause) }
func (e *Error) Unwrap() error { return e.Cause }

// Profile identifies one exact protocol implementation.
type Profile struct {
	ID          string
	GameVersion string
	Protocol    int32
}

// Target selects either a host:port address or an exact Featured/Creator Experience.
type Target struct {
	Address    string
	Experience string
}

// Authentication selects a host-owned token source or an explicit offline name.
// TokenSource is never persisted by this package.
type Authentication struct {
	TokenSource oauth2.TokenSource
	OfflineName string
}

// Options controls one session. Packet payloads can include credentials and
// private server data. Enable ObservePackets only for a trusted consumer.
type Options struct {
	ProfileID       string
	Target          Target
	Authentication  Authentication
	ConnectTimeout  time.Duration
	FollowTransfers bool
	ObservePackets  bool
	QueueSize       int
}

// Packet is an immutable copy of a post-transport packet observation. Payload
// is absent when PayloadOmitted is true. Direction may be unknown.
type Packet struct {
	ID                               uint32
	SenderSubClient, TargetSubClient byte
	Direction                        string
	Payload                          []byte
	PayloadBytes                     int
	PayloadOmitted                   bool
}

// Form contains the server's original form JSON when observed.
type Form struct {
	ID  uint32
	Raw json.RawMessage
}
type Transfer struct {
	Target      string
	ReloadWorld bool
}

// Observation is ordered within a session. Sequence gaps and Stats.Dropped
// indicate observations lost to the bounded queue.
type Observation struct {
	Sequence uint64
	Kind     string
	At       time.Time
	Hop      int
	Packet   *Packet
	Form     *Form
	Transfer *Transfer
	Message  string
}

// Stats describes observation delivery and session lifecycle.
type Stats struct {
	Profile                            Profile
	Closed                             bool
	Observed, Dropped, OmittedPayloads uint64
}

// Session owns a connection until Close or cancellation of the Connect context.
// Next returns a copy of an observation and respects its own context.
type Session interface {
	Next(context.Context) (Observation, error)
	Stats() Stats
	Close() error
}

// Adapter supplies exact profiles and opens a session. Implementations must
// honour cancellation and the ownership and observation contract of Session.
type Adapter interface {
	Profiles() []Profile
	Connect(context.Context, Options) (Session, error)
}

// DefaultAdapter returns the bundled protocol implementation.
func DefaultAdapter() Adapter { return nativeAdapter{} }

// Profiles lists the exact profiles supported by the bundled adapter.
func Profiles() []Profile { return DefaultAdapter().Profiles() }

// Connect opens a session with the bundled adapter.
func Connect(ctx context.Context, options Options) (Session, error) {
	return ConnectWith(ctx, DefaultAdapter(), options)
}

// ConnectWith validates selection before invoking a replaceable adapter.
func ConnectWith(ctx context.Context, adapter Adapter, options Options) (Session, error) {
	if adapter == nil {
		return nil, &Error{Stage: "validate", Cause: ErrInvalidOptions}
	}
	if err := validate(ctx, adapter.Profiles(), options); err != nil {
		return nil, err
	}
	session, err := adapter.Connect(ctx, options)
	if session == nil && err == nil {
		return nil, &Error{Stage: "connect", Cause: errors.New("adapter returned no session")}
	}
	if err != nil {
		var typed *Error
		if !errors.As(err, &typed) {
			err = &Error{Stage: "connect", Cause: err}
		}
	}
	return session, err
}

func validate(ctx context.Context, profiles []Profile, options Options) error {
	invalid := func(message string) error {
		return &Error{Stage: "validate", Cause: fmt.Errorf("%w: %s", ErrInvalidOptions, message)}
	}
	if ctx == nil {
		return invalid("context is required")
	}
	if err := ctx.Err(); err != nil {
		return &Error{Stage: "connect", Cause: err}
	}
	var supported bool
	for _, p := range profiles {
		if p.ID == options.ProfileID && p.ID != "" {
			supported = true
			break
		}
	}
	if !supported {
		return &Error{Stage: "profile", Cause: fmt.Errorf("%w: %q", ErrUnsupportedProfile, options.ProfileID)}
	}
	address, experience := strings.TrimSpace(options.Target.Address), strings.TrimSpace(options.Target.Experience)
	if (address != "") == (experience != "") || strings.ContainsAny(address+experience, "\r\n") {
		return invalid("select one address or experience")
	}
	if address != "" {
		host, port, err := net.SplitHostPort(address)
		n, portErr := strconv.ParseUint(port, 10, 16)
		if err != nil || host == "" || portErr != nil || n == 0 {
			return invalid("address must be host:port")
		}
	}
	if (options.Authentication.TokenSource != nil) == (strings.TrimSpace(options.Authentication.OfflineName) != "") {
		return invalid("select a token source or offline name")
	}
	if len(options.Authentication.OfflineName) > 64 || strings.ContainsAny(options.Authentication.OfflineName, "\r\n") {
		return invalid("invalid offline name")
	}
	if experience != "" && options.Authentication.TokenSource == nil {
		return invalid("experiences require a token source")
	}
	if options.ConnectTimeout < 0 || options.ConnectTimeout > 30*time.Minute {
		return invalid("connect timeout must be at most 30 minutes")
	}
	if options.QueueSize < 0 || options.QueueSize > 4096 {
		return invalid("queue size must be at most 4096")
	}
	return nil
}
