package golem

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// AdapterSchema identifies the negotiated adapter message and event contract.
const AdapterSchema = "bedrockdebugproxy.golem.v2"

// Ready retains the v1 outer schema so older clients can use the mailbox.
type Ready struct {
	Schema  string   `json:"schema"`
	Boot    string   `json:"boot"`
	Runtime string   `json:"runtime"`
	Adapter *Adapter `json:"adapter,omitempty"`
}

type Adapter struct {
	Schema       string       `json:"schema"`
	ID           string       `json:"id"`
	Version      string       `json:"version"`
	Server       Server       `json:"server"`
	Capabilities Capabilities `json:"capabilities"`
}

type Server struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Capabilities struct {
	PlayerActions  []string `json:"player_actions"`
	SessionActions []string `json:"session_actions"`
	Events         bool     `json:"events"`
}

type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// AdapterEvent describes the ordered journal envelope. The outer v1 schema
// remains readable by legacy journal consumers.
type AdapterEvent struct {
	Schema        string          `json:"schema"`
	AdapterSchema string          `json:"adapter_schema"`
	AdapterID     string          `json:"adapter_id"`
	Boot          string          `json:"boot"`
	Sequence      uint64          `json:"sequence"`
	Time          string          `json:"time"`
	ElapsedNano   string          `json:"elapsed_nano"`
	Tick          int64           `json:"tick"`
	Kind          string          `json:"kind"`
	Data          json.RawMessage `json:"data"`
}

func (r Ready) Validate() error {
	if r.Schema != Schema || strings.TrimSpace(r.Boot) == "" {
		return errors.New("unsupported GolemAgent readiness schema or missing boot identity")
	}
	if r.Adapter == nil {
		return nil // Legacy v1 companion.
	}
	a := r.Adapter
	if a.Schema != AdapterSchema || strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.Version) == "" ||
		strings.TrimSpace(a.Server.Name) == "" || strings.TrimSpace(a.Server.Version) == "" ||
		a.Capabilities.PlayerActions == nil || a.Capabilities.SessionActions == nil {
		return errors.New("unsupported or incomplete Golem adapter handshake")
	}
	return nil
}

// ReadReady reads the current adapter handshake without submitting an action.
func ReadReady(directory string) (Ready, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return Ready{}, fmt.Errorf("open GolemAgent data directory: %w", err)
	}
	defer func() { _ = root.Close() }()
	return readReady(root)
}

func readReady(root *os.Root) (Ready, error) {
	var ready Ready
	data, err := readBounded(root, "ready.json")
	if err != nil {
		return ready, fmt.Errorf("read GolemAgent readiness (install and start the companion plugin): %w", err)
	}
	if err := json.Unmarshal(data, &ready); err != nil {
		return ready, fmt.Errorf("decode readiness: %w", err)
	}
	return ready, ready.Validate()
}
