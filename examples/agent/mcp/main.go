package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if err := run(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 3 {
		return fmt.Errorf("usage: mcp SUITE CAPTURE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// #nosec G204 G702 -- The operator selects the trusted suite executable.
	cmd := exec.CommandContext(ctx, os.Args[1], "golem", "mcp", "--capture", os.Args[2])
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		_ = input.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = input.Close()
		_ = output.Close()
		return err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "capture-example", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.IOTransport{Reader: output, Writer: input}, nil)
	if err != nil {
		_ = input.Close()
		_ = output.Close()
		_ = cmd.Wait()
		return err
	}
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "packet_info", Arguments: map[string]any{}})
	closeErr := session.Close()
	waitErr := cmd.Wait()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if waitErr != nil {
		return waitErr
	}
	if reply.IsError {
		return fmt.Errorf("packet_info failed")
	}
	return json.NewEncoder(os.Stdout).Encode(reply.StructuredContent)
}
