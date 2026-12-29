package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	agent "github.com/NhanAZ/BedrockEngineeringSuite/api/v1"
)

func main() {
	if err := run(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 3 {
		return fmt.Errorf("usage: sdk SUITE CAPTURE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := agent.New(os.Args[1])
	if err != nil {
		return err
	}
	result, err := client.Analyze(ctx, os.Args[2])
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
