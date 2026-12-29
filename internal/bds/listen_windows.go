package bds

import (
	"context"
	"net"
	"syscall"
)

// Windows may defer wildcard bind conflicts. Request exclusive use before bind.
func exclusiveListenConfig() net.ListenConfig {
	return net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) error {
		var optionErr error
		if err := raw.Control(func(fd uintptr) {
			// SO_EXCLUSIVEADDRUSE is the complement of SO_REUSEADDR on Winsock.
			optionErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, ^syscall.SO_REUSEADDR, 1)
		}); err != nil {
			return err
		}
		return optionErr
	}}
}

func listenUDP(ctx context.Context, network, address string) (net.PacketConn, error) {
	config := exclusiveListenConfig()
	return config.ListenPacket(ctx, network, address)
}

func listenTCP(ctx context.Context, network, address string) (net.Listener, error) {
	config := exclusiveListenConfig()
	return config.Listen(ctx, network, address)
}
