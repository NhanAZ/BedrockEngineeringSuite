//go:build !windows

package bds

import (
	"context"
	"net"
)

func listenUDP(ctx context.Context, network, address string) (net.PacketConn, error) {
	return (&net.ListenConfig{}).ListenPacket(ctx, network, address)
}
