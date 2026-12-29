package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ProfileSelection must identify one exact profile or explicitly select the
// executable's current default.
type ProfileSelection struct {
	ID             string
	CurrentDefault bool
}

// NetworkOptions describes a single Golem network session.
type NetworkOptions struct {
	Server          string
	Profile         ProfileSelection
	AuthMode        string
	Capture         string
	FollowTransfers bool
}

// Operation is a supported network scenario operation.
type Operation string

const (
	WaitForm    Operation = "wait_form"
	CurrentForm Operation = "current_form"
	SelectForm  Operation = "select_form"
	SubmitForm  Operation = "submit_form"
	UseItem     Operation = "use_item"
	Chat        Operation = "chat"
	Wait        Operation = "wait"
	Stability   Operation = "stability"
	Observe     Operation = "observe"
	Report      Operation = "report"
	Quit        Operation = "quit"
)

// NetworkRequest is one JSON Lines scenario request. Duration uses Go
// duration syntax. Response carries the server form's JSON when required.
type NetworkRequest struct {
	Op       Operation       `json:"op"`
	ID       string          `json:"id,omitempty"`
	Message  string          `json:"message,omitempty"`
	Index    *int            `json:"index,omitempty"`
	Slot     *int            `json:"slot,omitempty"`
	Response json.RawMessage `json:"response,omitempty"`
	Duration string          `json:"duration,omitempty"`
}

// NetworkResponse is the versioned response envelope. Result depends on the
// operation and may contain private server data.
type NetworkResponse struct {
	Schema string          `json:"schema"`
	ID     string          `json:"id,omitempty"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// ResponseError preserves the structured error from a scenario response.
type ResponseError struct {
	ID      string
	Message string
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("network response %q: %s", e.ID, e.Message)
}

// Network runs a finite scenario and returns all complete responses, including
// a failing response when present. Cancellation terminates the subprocess and
// can leave an incomplete capture. Requests may already have had effects.
func (c *Client) Network(ctx context.Context, options NetworkOptions, requests []NetworkRequest) ([]NetworkResponse, error) {
	if strings.TrimSpace(options.Server) == "" {
		return nil, errors.New("network server is required")
	}
	profile := options.Profile
	if (strings.TrimSpace(profile.ID) != "") == profile.CurrentDefault {
		return nil, errors.New("select exactly one profile ID or the current default")
	}
	if options.AuthMode != "" && options.AuthMode != "device" && options.AuthMode != "none" {
		return nil, errors.New("authentication mode must be device or none")
	}
	var input bytes.Buffer
	encoder := json.NewEncoder(&input)
	for _, request := range requests {
		switch request.Op {
		case WaitForm, CurrentForm, SelectForm, SubmitForm, UseItem, Chat, Wait, Stability, Observe, Report, Quit:
		default:
			return nil, fmt.Errorf("unsupported network operation %q", request.Op)
		}
		if err := encoder.Encode(request); err != nil {
			return nil, fmt.Errorf("encode network request: %w", err)
		}
		if input.Len() > maxOutput {
			return nil, errors.New("network scenario exceeds SDK limit")
		}
	}
	var args []string
	if !profile.CurrentDefault {
		args = append(args, "--bedrock-version", profile.ID)
	}
	args = append(args, "golem", "network", "--server", options.Server,
		fmt.Sprintf("--follow-transfers=%t", options.FollowTransfers))
	if options.AuthMode != "" {
		args = append(args, "--auth", options.AuthMode)
	}
	if options.Capture != "" {
		args = append(args, "--capture", options.Capture)
	}
	data, resultErr := c.run(ctx, &input, args...)
	decoder := json.NewDecoder(bytes.NewReader(data))
	var responses []NetworkResponse
	for {
		var response NetworkResponse
		err := decoder.Decode(&response)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return responses, errors.Join(resultErr, fmt.Errorf("decode network response: %w", err))
		}
		if response.Schema != NetworkSchema {
			return responses, errors.Join(resultErr, fmt.Errorf("unsupported network schema %q", response.Schema))
		}
		responses = append(responses, response)
		if !response.OK {
			resultErr = errors.Join(resultErr, &ResponseError{ID: response.ID, Message: response.Error})
		}
	}
	if len(responses) == 0 && resultErr == nil {
		return nil, errors.New("network command returned no connection response")
	}
	return responses, resultErr
}
