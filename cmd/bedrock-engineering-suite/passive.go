package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/buildinfo"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/passivecapture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/terminal"
)

func runCaptureInterface(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("capture-interface", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	list := flags.Bool("list", false, "List available local interfaces")
	name := flags.String("interface", "", "Exact local interface name")
	root := flags.String("capture", "", "New capture directory")
	dumpcap := flags.String("dumpcap", "", "Absolute path to the installed dumpcap executable")
	syncEvents := flags.Bool("sync-each-event", false, "Sync each event")
	if code, done := parseOptions(flags, args, stdout, stderr); done {
		return code
	}
	if flags.NArg() != 0 || (*list && (*name != "" || *root != "")) ||
		(!*list && (*name == "" || *root == "")) {
		return usageError(stderr, flags.Name(), "Choose --list or both --interface and --capture.")
	}
	backend, err := passivecapture.Resolve(*dumpcap)
	if err != nil {
		terminal.Log(stderr, "ERROR", "%v", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *list {
		interfaces, err := backend.Interfaces(ctx)
		if err != nil {
			terminal.Log(stderr, "ERROR", "%v", err)
			return 1
		}
		if err := writeJSON(stdout, interfaces); err != nil {
			terminal.Log(stderr, "ERROR", "%v", err)
			return 1
		}
		return 0
	}
	recorder, err := capture.New(*root, capture.Options{
		Version: buildinfo.Version, Commit: buildinfo.Commit, SyncEachEvent: *syncEvents,
		RawLayers:   []string{"link_layer_frame"},
		Values:      map[string]string{"capture_mode": "passive_interface"},
		Limitations: []string{"passive capture exposes only frames delivered by the OS; backend drops may be unknown"},
	})
	if err != nil {
		terminal.Log(stderr, "ERROR", "%v", err)
		return 1
	}
	terminal.Log(stderr, "INFO", "Capturing on %s. Press Ctrl+C to stop.", *name)
	err = backend.Capture(ctx, *name, recorder)
	status := "closed"
	if err != nil {
		status = "failed"
	}
	err = errors.Join(err, recorder.Close(status, err), recorder.Err())
	if err != nil {
		terminal.Log(stderr, "ERROR", "%v", err)
		return 1
	}
	if err := writeJSON(stdout, map[string]string{"capture": *root, "status": status}); err != nil {
		terminal.Log(stderr, "ERROR", "%v", err)
		return 1
	}
	return 0
}
