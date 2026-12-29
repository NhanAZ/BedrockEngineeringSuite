// Package dragonflyagent provides a local Golem mailbox for an embedded Dragonfly world.
package dragonflyagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
	"github.com/google/uuid"
)

const revision = "0c07324ab0b81a36fd4db54c55d3ed72ebc403cb"

var playerActions = []string{"state", "position", "isOnline", "isAlive", "teleport", "chat", "quit"}
var sessionActions = []string{"capabilities", "spawn", "list", "reset", "subscribe", "events"}
var namePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,15}$`)

// Agent owns only the synthetic players it creates in the supplied world.
// The host must run Run once and wait for it to return before closing the world.
type Agent struct {
	world         *world.World
	box           *mailbox
	players       map[string]*world.EntityHandle
	mu            sync.Mutex
	subscriptions map[string]bool
	events        []map[string]any
	eventSequence uint64
}

// New opens a private mailbox. The directory must be dedicated to this agent.
func New(directory string, w *world.World) (*Agent, error) {
	if w == nil {
		return nil, errors.New("a world is required")
	}
	// A consuming executable normally includes dependency build information.
	// Reject a different or locally replaced Dragonfly when it is available.
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/df-mc/dragonfly" &&
				(dep.Version != "v0.11.7-0.20261223100116-0c07324ab0b8" || dep.Replace != nil) {
				return nil, errors.New("Dragonfly dependency does not match the reviewed revision")
			}
		}
	}
	box, err := openMailbox(directory)
	if err != nil {
		return nil, err
	}
	a := &Agent{world: w, box: box, players: make(map[string]*world.EntityHandle), subscriptions: make(map[string]bool)}
	if err := box.start(playerActions, sessionActions); err != nil {
		box.close()
		return nil, err
	}
	return a, nil
}

// Run processes requests until cancellation or a mailbox failure.
func (a *Agent) Run(ctx context.Context) (err error) {
	defer a.box.close()
	defer func() { err = errors.Join(err, a.reset(context.Background())) }()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := a.box.pump(ctx, a.execute); err != nil {
				return err
			}
		}
	}
}

func (a *Agent) reset(ctx context.Context) error {
	_, err := world.Call(ctx, a.world, func(tx *world.Tx) (bool, error) {
		for name, h := range a.players {
			if e, ok := h.Entity(tx); ok {
				_ = e.(*player.Player).Close()
			}
			delete(a.players, name)
		}
		return true, nil
	})
	return err
}

type request struct {
	ID     string                     `json:"id"`
	Op     string                     `json:"op"`
	Player string                     `json:"player"`
	Args   map[string]json.RawMessage `json:"args"`
}

type actionError struct{ code, message string }

func (e *actionError) Error() string { return e.message }
func invalid(message string) error   { return &actionError{"invalid_argument", message} }

func stringArg(args map[string]json.RawMessage, key string) (string, error) {
	var s string
	if raw := args[key]; len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", invalid(key + " must be a bounded string")
	}
	if err := json.Unmarshal(args[key], &s); err != nil || len(s) > 32768 {
		return "", invalid(key + " must be a bounded string")
	}
	return s, nil
}

func coordinate(args map[string]json.RawMessage, key string) (float64, error) {
	var n float64
	if raw := args[key]; len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return 0, invalid(key + " must be a finite coordinate")
	}
	if err := json.Unmarshal(args[key], &n); err != nil || math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 30000000 {
		return 0, invalid(key + " must be a finite coordinate")
	}
	return n, nil
}

func state(p *player.Player) map[string]any {
	pos := p.Position()
	return map[string]any{"name": p.Name(), "spawned": true, "online": false, "alive": !p.Dead(),
		"position": map[string]float64{"x": pos[0], "y": pos[1], "z": pos[2]}, "health": p.Health()}
}

func (a *Agent) execute(ctx context.Context, r request) (any, error) {
	_, err := world.Call(ctx, a.world, func(tx *world.Tx) (bool, error) {
		a.box.tick.Store(tx.CurrentTick())
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	allowed := map[string][]string{
		"capabilities": {}, "spawn": {"name"}, "list": {}, "reset": {}, "subscribe": {"class"}, "events": {"after"},
		"state": {}, "position": {}, "isOnline": {}, "isAlive": {}, "teleport": {"x", "y", "z"}, "chat": {"message"}, "quit": {"reason"},
	}
	keys, ok := allowed[r.Op]
	if !ok {
		return nil, &actionError{"unsupported_action", "Unsupported adapter action"}
	}
	for key := range r.Args {
		found := false
		for _, k := range keys {
			if key == k {
				found = true
				break
			}
		}
		if !found {
			return nil, invalid("Unknown argument " + key)
		}
	}
	switch r.Op {
	case "capabilities":
		return map[string]any{"runtime": "dragonfly-local/0.1.0", "evidence": "server_side_simulation",
			"action_schema": "urn:bedrock-engineering-suite:golem:actions:1", "player_actions": playerActions,
			"session_actions": sessionActions, "limitations": []string{"No network peer or rendering", "Synthetic players are outside the server connection registry"}}, nil
	case "list":
		names := make([]string, 0, len(a.players))
		for name := range a.players {
			names = append(names, name)
		}
		sort.Strings(names)
		return names, nil
	case "reset":
		if err := a.reset(ctx); err != nil {
			return nil, err
		}
		return map[string]bool{"reset": true}, nil
	case "subscribe":
		name, err := stringArg(r.Args, "class")
		if err != nil {
			return nil, err
		}
		switch name {
		case "PlayerJoin", "PlayerQuit", "PlayerChat", "PlayerTeleport":
		default:
			return nil, invalid("Unsupported event class")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.subscriptions[name] = true
		return map[string]any{"class": name, "after": a.eventSequence}, nil
	case "events":
		var after uint64
		if raw, ok := r.Args["after"]; ok {
			if err := json.Unmarshal(raw, &after); err != nil {
				return nil, invalid("Invalid event cursor")
			}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.events) > 0 && after < a.events[0]["sequence"].(uint64)-1 {
			return nil, invalid("Event cursor expired")
		}
		events := make([]map[string]any, 0)
		for _, e := range a.events {
			if e["sequence"].(uint64) > after {
				events = append(events, e)
			}
		}
		return map[string]any{"next": a.eventSequence, "events": events}, nil
	}
	if r.Op == "spawn" {
		name, err := stringArg(r.Args, "name")
		if err != nil {
			return nil, err
		}
		if !namePattern.MatchString(name) {
			return nil, invalid("Invalid simulation name")
		}
		if len(a.players) >= 32 {
			return nil, &actionError{"resource_limit", "32-player limit reached"}
		}
		for n := range a.players {
			if strings.EqualFold(n, name) {
				return nil, invalid("Name already in use")
			}
		}
		return world.Call(ctx, a.world, func(tx *world.Tx) (any, error) {
			a.box.tick.Store(tx.CurrentTick())
			for e := range tx.Players() {
				if p, ok := e.(*player.Player); ok && strings.EqualFold(p.Name(), name) {
					return nil, invalid("Name already in use")
				}
			}
			h := world.EntitySpawnOpts{ID: uuid.New(), Position: a.world.Spawn().Vec3Middle()}.New(player.Type, player.Config{Name: name})
			p := tx.AddEntity(h).(*player.Player)
			p.Handle(&observer{agent: a, name: name})
			a.players[name] = h
			a.observe("PlayerJoin", name, nil)
			return state(p), nil
		})
	}
	h, ok := a.players[r.Player]
	if !ok {
		return nil, invalid("Unknown simulated player")
	}
	return world.Call(ctx, a.world, func(tx *world.Tx) (any, error) {
		a.box.tick.Store(tx.CurrentTick())
		e, ok := h.Entity(tx)
		if !ok {
			return nil, invalid("Player is no longer in the world")
		}
		p := e.(*player.Player)
		switch r.Op {
		case "state":
			return state(p), nil
		case "position":
			return state(p)["position"], nil
		case "isOnline":
			return false, nil
		case "isAlive":
			return !p.Dead(), nil
		case "teleport":
			x, err := coordinate(r.Args, "x")
			if err != nil {
				return nil, err
			}
			y, err := coordinate(r.Args, "y")
			if err != nil {
				return nil, err
			}
			z, err := coordinate(r.Args, "z")
			if err != nil {
				return nil, err
			}
			p.Teleport(mgl64.Vec3{x, y, z})
			return map[string]bool{"success": true}, nil
		case "chat":
			msg, err := stringArg(r.Args, "message")
			if err != nil {
				return nil, err
			}
			p.Chat(msg)
			return map[string]bool{"success": true}, nil
		case "quit":
			if _, ok := r.Args["reason"]; ok {
				reason, err := stringArg(r.Args, "reason")
				if err != nil {
					return nil, err
				}
				p.Disconnect(reason)
			} else if err := p.Close(); err != nil {
				return nil, err
			}
			delete(a.players, r.Player)
			return map[string]bool{"closed": true}, nil
		default:
			return nil, fmt.Errorf("unexpected action %s", r.Op)
		}
	})
}

type observer struct {
	player.NopHandler
	agent *Agent
	name  string
}

func (h *observer) HandleChat(ctx *player.Context, _ *string) {
	h.agent.box.tick.Store(ctx.Player().Tx().CurrentTick())
	h.agent.observe("PlayerChat", h.name, map[string]any{"cancelled": ctx.Cancelled()})
}
func (h *observer) HandleTeleport(ctx *player.Context, _ mgl64.Vec3) {
	h.agent.box.tick.Store(ctx.Player().Tx().CurrentTick())
	h.agent.observe("PlayerTeleport", h.name, map[string]any{"cancelled": ctx.Cancelled()})
}
func (h *observer) HandleQuit(p *player.Player) {
	h.agent.box.tick.Store(p.Tx().CurrentTick())
	h.agent.observe("PlayerQuit", h.name, nil)
}

func (a *Agent) observe(class, name string, data map[string]any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.subscriptions[class] {
		return
	}
	a.eventSequence++
	e := map[string]any{"sequence": a.eventSequence, "class": class, "player": name, "cancelled": false}
	for k, v := range data {
		e[k] = v
	}
	a.events = append(a.events, e)
	if len(a.events) > 4096 {
		a.events = a.events[1:]
	}
	if err := a.box.record("event", e); err != nil {
		a.box.setFailure(err)
	}
}
