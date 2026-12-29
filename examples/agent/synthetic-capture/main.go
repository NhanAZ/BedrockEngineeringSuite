// This example creates a synthetic capture for local agent SDK demonstrations.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

func run(path string) error {
	r, err := capture.New(path, capture.Options{})
	if err != nil {
		return err
	}
	for range 3 {
		if _, err := r.Record(context.Background(), capture.Record{Event: capture.Event{
			Kind: "packet.decoded", Packet: &capture.PacketInfo{ID: 1, Name: "Fixture"},
		}}); err != nil {
			_ = r.Close("incomplete", err)
			return err
		}
	}
	return r.Close("closed", nil)
}

func main() {
	if len(os.Args) != 2 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: synthetic-capture NEW_DIRECTORY")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
