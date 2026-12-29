// Package v1 provides a typed client for the suite's versioned CLI contracts.
// It runs the operator-selected executable and keeps private diagnostics local
// to the caller. See docs/agent-api.md for compatibility and lifecycle rules.
package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

const (
	// CaptureSchema is the identity used by capture analysis.
	CaptureSchema = "bedrockdebugproxy.capture.v1"
	// NetworkSchema is the identity used by network scenario responses.
	NetworkSchema = "bedrockdebugproxy.golem.network.v1"
	maxOutput     = 32 << 20
	maxDiagnostic = 64 << 10
)

// Client invokes a trusted suite executable. A Client is safe for concurrent use.
type Client struct{ executable string }

// New selects the executable to run. The caller is responsible for trusting it.
func New(executable string) (*Client, error) {
	if strings.TrimSpace(executable) == "" {
		return nil, errors.New("suite executable is required")
	}
	return &Client{executable: executable}, nil
}

// CommandError describes a failed process. Diagnostics may contain private
// paths or account information and should be handled as sensitive data.
type CommandError struct {
	ExitCode    int
	Diagnostics string
	Cause       error
}

func (e *CommandError) Error() string {
	return fmt.Sprintf("suite command failed (exit %d): %v", e.ExitCode, e.Cause)
}
func (e *CommandError) Unwrap() error { return e.Cause }

// ErrOutputLimit indicates that a subprocess exceeded an SDK buffer limit.
var ErrOutputLimit = errors.New("suite output exceeds SDK limit")

type boundedBuffer struct {
	buffer   bytes.Buffer
	limit    int
	exceeded bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buffer.Len() {
		b.exceeded = true
		return 0, ErrOutputLimit
	}
	return b.buffer.Write(p)
}

func (c *Client) run(ctx context.Context, input io.Reader, args ...string) ([]byte, error) {
	if c == nil || c.executable == "" {
		return nil, errors.New("suite executable is required")
	}
	// #nosec G204 G702 -- The caller selects the trusted executable and arguments are passed without a shell.
	cmd := exec.CommandContext(ctx, c.executable, args...)
	stdout := &boundedBuffer{limit: maxOutput}
	stderr := &boundedBuffer{limit: maxDiagnostic}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, stdout, stderr
	err := cmd.Run()
	if err != nil || stdout.exceeded || stderr.exceeded {
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if stdout.exceeded || stderr.exceeded {
			err = errors.Join(err, ErrOutputLimit)
		}
		return stdout.buffer.Bytes(), &CommandError{ExitCode: code, Diagnostics: stderr.buffer.String(), Cause: err}
	}
	return stdout.buffer.Bytes(), nil
}

func decodeResult[T any](data []byte, commandErr error) (T, error) {
	var result T
	if len(data) == 0 && commandErr != nil {
		return result, commandErr
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, errors.Join(commandErr, fmt.Errorf("decode suite result: %w", err))
	}
	return result, commandErr
}

// Verification is the result of a capture integrity check. Issues can be
// present even when the command returns a CommandError.
type Verification struct {
	CaptureID string   `json:"capture_id"`
	Status    string   `json:"status"`
	Events    uint64   `json:"events"`
	Blobs     uint64   `json:"blobs"`
	Issues    []string `json:"issues"`
}

// Verify checks a capture directory and returns any available result on failure.
func (c *Client) Verify(ctx context.Context, capture string) (Verification, error) {
	data, err := c.run(ctx, nil, "verify", capture)
	return decodeResult[Verification](data, err)
}

// Analysis contains common fields from the capture analysis document.
type Analysis struct {
	Schema             string   `json:"schema"`
	CaptureID          string   `json:"capture_id"`
	Status             string   `json:"status"`
	Complete           bool     `json:"complete"`
	Limitations        []string `json:"limitations,omitempty"`
	ObservedEvents     uint64   `json:"observed_events"`
	VerificationIssues []string `json:"verification_issues,omitempty"`
}

// Analyze reads a capture and returns the available summary on failure.
func (c *Client) Analyze(ctx context.Context, capture string) (Analysis, error) {
	data, err := c.run(ctx, nil, "analyze", capture)
	result, err := decodeResult[Analysis](data, err)
	if result.Schema != CaptureSchema && (err == nil || result.Schema != "") {
		err = errors.Join(err, fmt.Errorf("unsupported capture schema %q", result.Schema))
	}
	return result, err
}
