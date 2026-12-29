package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrock"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"golang.org/x/oauth2"
)

// Each worker owns a complete single-client proxy. A separate listener for
// transfer reconnects keeps simultaneous transfers from sharing login state.
type sessionNetwork struct {
	minecraft.Network
	listener *sessionListener
}

func (n sessionNetwork) Listen(string) (minecraft.NetworkListener, error) {
	return n.listener, nil
}

type sessionListener struct {
	mu       sync.Mutex
	initial  net.Conn
	transfer minecraft.NetworkListener
	address  net.Addr
	id       int64
	armed    chan struct{}
	closed   chan struct{}
	once     sync.Once
}

func (l *sessionListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	if l.initial != nil {
		conn := l.initial
		l.initial = nil
		l.mu.Unlock()
		return conn, nil
	}
	l.mu.Unlock()
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	case <-l.armed:
		return l.transfer.Accept()
	}
}

func (l *sessionListener) armTransfer() {
	if l.transfer != nil {
		select {
		case l.armed <- struct{}{}:
		case <-l.closed:
		}
	}
}

func (l *sessionListener) Close() error {
	var err error
	l.once.Do(func() {
		close(l.closed)
		l.mu.Lock()
		if l.initial != nil {
			err = l.initial.Close()
			l.initial = nil
		}
		l.mu.Unlock()
		if l.transfer != nil {
			err = errors.Join(err, l.transfer.Close())
		}
	})
	return err
}

func (l *sessionListener) Addr() net.Addr { return l.address }
func (l *sessionListener) ID() int64      { return l.id }
func (l *sessionListener) PongData(data []byte) {
	if l.transfer != nil {
		l.transfer.PongData(data)
	}
}

type synchronizedOutput struct {
	mu sync.Mutex
	w  io.Writer
}

func (w *synchronizedOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.w.Write(p)
}

type sessionOutput struct {
	output *synchronizedOutput
	id     string
}

func (w sessionOutput) Write(p []byte) (int, error) {
	_, err := w.output.Write([]byte("[" + w.id + "] " + string(p)))
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func (r *Runner) runConcurrent(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	failures := bedrock.NewFailureSink(cancel)
	logger := slog.New(bedrock.NewCaptureLogHandler(r.config.Recorder, failures, "proxy-listener", "", "downstream", nil))
	base := minecraft.NewRakNet(logger)
	transport := r.config.Datagrams.Wrap(base, logger, "proxy-listener", "", "downstream", 0)
	listener, err := transport.Listen(r.config.ListenAddress)
	if err != nil {
		return fmt.Errorf("listen for Bedrock clients: %w", err)
	}
	defer func() { _ = listener.Close() }()
	stop := context.AfterFunc(runCtx, func() { _ = listener.Close() })
	defer stop()

	output := &synchronizedOutput{w: r.config.Output}
	rootConfig := r.config
	rootConfig.clientSessionID = "proxy-listener"
	root := &Runner{config: rootConfig}
	if err := root.record("proxy.start", capture.SeverityInfo, root.startProfile(map[string]any{
		"mode": "proxy", "listen_address": r.config.ListenAddress, "upstream_address": r.config.UpstreamAddress,
		"max_clients": r.config.MaxClients, "follow_transfers": r.config.FollowTransfers,
		"allow_unauthenticated_client": r.config.AllowUnauthenticatedClient,
		"protocol_id":                  minecraft.DefaultProtocol.ID(), "game_version": minecraft.DefaultProtocol.Ver(),
	})); err != nil {
		return err
	}
	slots := make(chan struct{}, r.config.MaxClients)
	var workers sync.WaitGroup
	provider := minecraft.NewStatusProvider("Bedrock Engineering Suite", r.config.UpstreamAddress)
	var pongMu sync.Mutex
	updatePong := func() {
		pongMu.Lock()
		defer pongMu.Unlock()
		status := provider.ServerStatus(len(slots), r.config.MaxClients)
		var port int
		if _, p, e := net.SplitHostPort(listener.Addr().String()); e == nil {
			port, _ = strconv.Atoi(p)
		}
		listener.PongData([]byte(fmt.Sprintf("MCPE;%v;%v;%v;%v;%v;%v;%v;Creative;1;%v;%v;0;0;",
			status.ServerName, protocol.CurrentProtocol, protocol.CurrentVersion, status.PlayerCount,
			status.MaxPlayers, listener.ID(), status.ServerSubName, port, port)))
	}
	updatePong()
	if err := root.record("proxy.listening", capture.SeverityInfo, map[string]any{
		"listen_address": listener.Addr().String(), "max_clients": r.config.MaxClients,
	}); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(output, "Listening on %s and forwarding to %s.\n", listener.Addr(), r.config.UpstreamAddress)
	var tokens oauth2.TokenSource
	if r.config.TokenSource != nil {
		tokens = oauth2.ReuseTokenSource(nil, r.config.TokenSource)
	}
	var sequence uint64
	var runErr error
	for {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			if runCtx.Err() == nil {
				runErr = fmt.Errorf("accept Bedrock client: %w", acceptErr)
			}
			break
		}
		select {
		case slots <- struct{}{}:
		default:
			if err := root.record("proxy.client_rejected", capture.SeverityWarn, map[string]any{
				"remote_address": conn.RemoteAddr().String(), "reason": "maximum_clients",
			}); err != nil {
				failures.Set(err)
			}
			_ = conn.Close()
			continue
		}
		updatePong()
		sequence++
		id := fmt.Sprintf("session-%d", sequence)
		var transfer minecraft.NetworkListener
		address, serverID := listener.Addr(), listener.ID()
		if r.config.FollowTransfers {
			host, _, splitErr := net.SplitHostPort(address.String())
			if splitErr == nil {
				transferTransport := r.config.Datagrams.Wrap(base, logger, id, "", "downstream", 0)
				transfer, splitErr = transferTransport.Listen(net.JoinHostPort(host, "0"))
			}
			if splitErr != nil {
				_ = conn.Close()
				<-slots
				updatePong()
				_, _ = fmt.Fprintf(output, "[%s] Cannot open transfer listener: %v\n", id, splitErr)
				continue
			}
			address, serverID = transfer.Addr(), transfer.ID()
		}
		virtual := &sessionListener{initial: conn, transfer: transfer, address: address, id: serverID,
			armed: make(chan struct{}, 1), closed: make(chan struct{})}
		config := r.config
		config.MaxClients = 1
		config.clientSessionID = id
		config.clientListener = virtual
		config.clientNetwork = sessionNetwork{Network: base, listener: virtual}
		config.Output = sessionOutput{output: output, id: id}
		if tokens != nil {
			config.TokenSource = oauth2.ReuseTokenSource(nil, tokens)
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() {
				_ = virtual.Close()
				<-slots
				updatePong()
			}()
			worker := &Runner{config: config}
			if err := worker.Run(runCtx); err != nil && runCtx.Err() == nil {
				if recordErr := worker.record("proxy.client_error", capture.SeverityWarn, map[string]any{"error": err.Error()}); recordErr != nil {
					failures.Set(recordErr)
				}
				_, _ = fmt.Fprintf(output, "[%s] Client session ended: %v\n", id, err)
			}
		}()
	}
	cancel()
	workers.Wait()
	return errors.Join(runErr, failures.Err())
}
