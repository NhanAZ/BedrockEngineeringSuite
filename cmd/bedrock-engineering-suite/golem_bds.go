package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bds"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/experience"
	"golang.org/x/oauth2"
)

func resolveNetworkTarget(ctx context.Context, selector string, tokens oauth2.TokenSource) (*experience.Target, *bds.Process, error) {
	prefix, directory, found := strings.Cut(selector, ":")
	if found && strings.EqualFold(prefix, "nethernet-local") {
		host, port, err := net.SplitHostPort(directory)
		ip := net.ParseIP(host)
		portNumber, portErr := strconv.ParseUint(port, 10, 16)
		if err != nil || ip == nil || !ip.IsLoopback() || portErr != nil || portNumber == 0 {
			return nil, nil, errors.New("nethernet-local requires a literal loopback IP and port")
		}
		if tokens == nil {
			return nil, nil, errors.New("local NetherNet requires --auth device")
		}
		address := "http://" + net.JoinHostPort(ip.String(), strconv.FormatUint(portNumber, 10))
		return &experience.Target{Selector: selector, Address: address, Transport: "nethernet",
			Network: experience.NewLocalNetherNetNetwork(), TokenSource: tokens}, nil, nil
	}
	// Preserve literal HOST:PORT targets, including a host named "bds".
	if _, port, err := net.SplitHostPort(selector); err == nil {
		if _, err := strconv.ParseUint(port, 10, 16); err == nil {
			target, resolveErr := experience.Resolve(ctx, selector, tokens, nil)
			return target, nil, resolveErr
		}
	}
	if !found || !strings.EqualFold(prefix, "bds") {
		target, err := experience.Resolve(ctx, selector, tokens, nil)
		return target, nil, err
	}
	if tokens == nil {
		return nil, nil, errors.New("managed BDS requires --auth device")
	}
	instance, err := bds.OpenInstance(strings.TrimSpace(directory))
	if err != nil {
		return nil, nil, &bds.LifecycleError{Code: "invalid_instance", Err: err}
	}
	process, err := bds.Start(ctx, instance.Directory)
	if err != nil {
		return nil, nil, err
	}
	target := &experience.Target{
		Selector: selector, Name: instance.Name, Transport: "nethernet",
		Address: "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(instance.IPv4Port)),
		Network: experience.NewLocalNetherNetNetwork(), TokenSource: tokens,
	}
	return target, process, nil
}

func stopManagedBDS(process *bds.Process) error {
	if process == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := process.Stop(ctx); err != nil {
		return fmt.Errorf("stop managed BDS: %w", err)
	}
	return nil
}
