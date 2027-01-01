package main

import (
	"context"
	"fmt"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bds"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	bdsContract   = "bedrock-engineering-suite.bds.v1"
	maxBDSLogTail = 64 << 10
)

type bdsNameRequest struct {
	Name string `json:"name" jsonschema:"BDS instance name"`
}

type bdsCreateRequest struct {
	Name    string `json:"name" jsonschema:"New BDS instance name"`
	BuildID string `json:"build_id" jsonschema:"ID returned by bds_list_builds"`
}

type bdsLogRequest struct {
	Name     string `json:"name" jsonschema:"BDS instance name"`
	MaxBytes int    `json:"max_bytes,omitempty" jsonschema:"Maximum log bytes, from 1 to 65536; default 8192"`
}

type bdsGameTestRequest struct {
	Name    string `json:"name"`
	Command string `json:"command" jsonschema:"One gametest command without a leading slash."`
}

func registerBDSTools(server *mcp.Server, manager *bds.Manager, timeout time.Duration) {
	addGolemTool(server, "bds_gametest", "Send one GameTest command to a BDS process owned by this server. Check the log for results.", timeout,
		func(ctx context.Context, in bdsGameTestRequest) (any, error) {
			if err := manager.GameTestCommand(ctx, in.Name, in.Command); err != nil {
				return nil, err
			}
			return map[string]any{"schema": bdsContract, "name": in.Name, "sent": true}, nil
		})
	addGolemTool(server, "bds_list_builds", "List local BDS installation receipts. Select a build by ID when creating an instance.", timeout,
		func(_ context.Context, _ struct{}) (any, error) {
			builds, err := manager.ListBuilds()
			if err != nil {
				return nil, err
			}
			return map[string]any{"schema": bdsContract, "builds": builds}, nil
		})
	addGolemTool(server, "bds_list_instances", "List managed BDS instances and their ownership state.", timeout,
		func(_ context.Context, _ struct{}) (any, error) {
			instances, err := manager.ListInstances()
			if err != nil {
				return nil, err
			}
			return map[string]any{"schema": bdsContract, "instances": instances}, nil
		})
	addGolemTool(server, "bds_create_instance", "Create a fresh isolated instance from an installed build. Existing instances are preserved.", timeout,
		func(ctx context.Context, in bdsCreateRequest) (any, error) {
			instance, err := manager.Create(ctx, in.BuildID, in.Name)
			if err != nil {
				return nil, err
			}
			return map[string]any{"schema": bdsContract, "instance": instance}, nil
		})
	addGolemTool(server, "bds_start_instance", "Start a managed BDS instance. The MCP server owns the process until stopped or disconnected.", timeout,
		func(ctx context.Context, in bdsNameRequest) (any, error) {
			if err := manager.Start(ctx, in.Name); err != nil {
				return nil, err
			}
			return map[string]any{"schema": bdsContract, "name": in.Name, "state": "running"}, nil
		})
	addGolemTool(server, "bds_stop_instance", "Stop a BDS process owned by this MCP server.", timeout,
		func(ctx context.Context, in bdsNameRequest) (any, error) {
			if err := manager.Stop(ctx, in.Name); err != nil {
				return nil, err
			}
			return map[string]any{"schema": bdsContract, "name": in.Name, "state": "stopped"}, nil
		})
	addGolemTool(server, "bds_log_tail", "Read a bounded local BDS log tail. Logs may contain private server information.", timeout,
		func(_ context.Context, in bdsLogRequest) (any, error) {
			if in.MaxBytes == 0 {
				in.MaxBytes = 8192
			}
			if in.MaxBytes < 1 || in.MaxBytes > maxBDSLogTail {
				return nil, fmt.Errorf("max_bytes must be between 1 and %d", maxBDSLogTail)
			}
			data, truncated, err := manager.LogTail(in.Name, int64(in.MaxBytes))
			if err != nil {
				return nil, err
			}
			return map[string]any{"schema": bdsContract, "name": in.Name, "tail": string(data), "truncated": truncated}, nil
		})
}
