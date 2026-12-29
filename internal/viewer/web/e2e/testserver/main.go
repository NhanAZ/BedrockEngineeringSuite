package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/captureimport"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/viewer"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (runErr error) {
	root, err := os.MkdirTemp("", "bedrock-engineering-suite-viewer-playwright-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(root); err != nil {
			runErr = errors.Join(runErr, err)
		}
	}()

	recorder, err := capture.New(root, capture.Options{CaptureID: "playwright-synthetic"})
	if err != nil {
		return err
	}
	if _, err := recorder.Record(context.Background(), capture.Record{
		Event: capture.Event{
			SessionID:    "fixture-1",
			ConnectionID: "fixture-1/downstream-1",
			Kind:         "packet.decoded",
			Direction:    capture.DirectionServerToClient,
			Channel:      "bridge",
			Source:       &capture.Endpoint{Network: "udp", Address: "192.0.2.1:19132"},
			Destination:  &capture.Endpoint{Network: "udp", Address: "[2001:db8::1]:12345"},
			Packet: &capture.PacketInfo{
				ID:           58,
				Name:         "LevelChunk",
				DecodeStatus: "decoded",
			},
			Data: json.RawMessage(`{"dimension":0,"position":{"x":8,"z":-2},"label":"synthetic level chunk"}`),
		},
		Raw:            []byte{0, 1, 2, 3, 4, 5},
		MediaType:      "application/octet-stream",
		Representation: "packet_payload",
	}); err != nil {
		return err
	}
	if _, err := recorder.Record(context.Background(), capture.Record{Event: capture.Event{
		SessionID:    "fixture-2",
		ConnectionID: "fixture-2/downstream-1",
		Kind:         "packet.decode_error",
		Severity:     capture.SeverityError,
		Direction:    capture.DirectionClientToServer,
		Packet:       &capture.PacketInfo{ID: 9, Name: "Text", DecodeStatus: "decode_error"},
		Error:        &capture.ErrorInfo{Operation: "decode", Message: "synthetic decode failure"},
	}}); err != nil {
		return err
	}
	if err := recorder.Close("closed", nil); err != nil {
		return err
	}

	view, err := viewer.Open(root, viewer.Options{BlobPreviewBytes: 64})
	if err != nil {
		return err
	}
	wireRoot := filepath.Join(root, "wire")
	wireRecorder, err := capture.New(wireRoot, capture.Options{
		GeneratorName: "bedrock-engineering-suite",
		Values:        map[string]string{"protocol_id": strconv.Itoa(int(protocol.CurrentProtocol))},
	})
	if err != nil {
		return err
	}
	if _, err := wireRecorder.Record(context.Background(), capture.Record{
		Event: capture.Event{Kind: "packet.raw", Direction: capture.DirectionServerToClient,
			Packet: &capture.PacketInfo{ID: packet.IDUpdateBlock, Name: "UpdateBlock"}},
		Raw: []byte{2, 1, 0, 0x81, 0, 1, 0}, Representation: "bedrock_packet_payload",
	}); err != nil {
		return err
	}
	for _, raw := range [][]byte{{1, 4, 0, 0, 0, 0, 0, 0, 0, 1, 42}, {2, 1}} {
		if _, err := wireRecorder.Record(context.Background(), capture.Record{
			Event: capture.Event{Kind: "packet.raw", Direction: capture.DirectionServerToClient,
				Packet: &capture.PacketInfo{ID: packet.IDClientCacheMissResponse, Name: "ClientCacheMissResponse"}},
			Raw: raw, Representation: "bedrock_packet_payload",
		}); err != nil {
			return err
		}
	}
	if _, err := wireRecorder.Record(context.Background(), capture.Record{
		Event: capture.Event{Kind: "packet.decoded", Direction: capture.DirectionServerToClient,
			Packet: &capture.PacketInfo{ID: packet.IDUpdateBlock, Name: "UpdateBlock", DecodeStatus: "decoded"},
			Data:   json.RawMessage(`{"fields":{"NewBlockRuntimeID":1}}`)},
	}); err != nil {
		return err
	}
	if err := wireRecorder.Close("closed", nil); err != nil {
		return err
	}
	wireView, err := viewer.Open(wireRoot, viewer.Options{BlobPreviewBytes: 64})
	if err != nil {
		return err
	}
	proxySource := filepath.Join(root, "proxypass.jsonl")
	const proxyFixture = `{"proxypass":1,"start":"2026-01-01T00:00:00Z","protocolVersion":2259}
{"time":"2026-01-01T00:00:01Z","direction":"server_bound","id":9,"name":"Text","bytes":"CQ==","observation":{"stage":"RECEIVED","sender":0,"target":0,"correlation":9007199254740993}}
{"time":"2026-01-01T00:00:02Z","direction":"server_bound","id":9,"name":"Text","bytes":"CQ==","observation":{"stage":"ENCODED","sender":0,"target":0,"correlation":9007199254740993}}
`
	if err := os.WriteFile(proxySource, []byte(proxyFixture), 0o600); err != nil {
		return err
	}
	proxyRoot := filepath.Join(root, "proxy-import")
	if _, err := captureimport.Import(context.Background(), "proxypass", proxySource, proxyRoot); err != nil {
		return err
	}
	proxyView, err := viewer.Open(proxyRoot, viewer.Options{})
	if err != nil {
		return err
	}
	// Classic PCAP containing an Ethernet/IPv4/UDP RakNet data datagram.
	frameSource, err := hex.DecodeString("d4c3b2a1020004000000000000000000ffff000001000000" +
		"01000000000000003200000032000000" +
		"0000000000000000000000000800" +
		"450000240000000040110000c0000201c6336402" +
		"4abc4abd001000008401000000000841")
	if err != nil {
		return err
	}
	framePath := filepath.Join(root, "frames.pcap")
	if err := os.WriteFile(framePath, frameSource, 0o600); err != nil {
		return err
	}
	frameRoot := filepath.Join(root, "frame-import")
	if _, err := captureimport.Import(context.Background(), "pcap", framePath, frameRoot); err != nil {
		return err
	}
	frameView, err := viewer.Open(frameRoot, viewer.Options{BlobPreviewBytes: 64})
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/playwright-test/", view.Handler("playwright-test"))
	mux.Handle("/wire-test/", wireView.Handler("wire-test"))
	mux.Handle("/proxy-test/", proxyView.Handler("proxy-test"))
	mux.Handle("/frame-test/", frameView.Handler("frame-test"))
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:4178")
	if err != nil {
		return err
	}
	defer func() {
		if err := listener.Close(); err != nil {
			log.Printf("close viewer test listener: %v", err)
		}
	}()

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
