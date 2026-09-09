// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package sandbox

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/localmcp"
	"github.com/nvidia/nemocua-cli/internal/openshell"
)

const sandboxLocalMCPRegistryPath = "/sandbox/.nemocua/mcp/servers.yaml"

type localMCPRegistryRuntime interface {
	Run(context.Context, ...string) (openshell.Result, error)
}

// SyncLocalMCP reconciles local MCP policy and registry state for a sandbox.
func (m *Manager) SyncLocalMCP(ctx context.Context, sandboxID string) error {
	return withSandboxPolicyLock(ctx, sandboxID, func() error {
		manager := m
		if m != nil && m.Store != nil {
			if record, err := m.Store.GetSandbox(sandboxID); err == nil {
				runtime, err := m.runtimeForRecord(record)
				if err != nil {
					return err
				}
				copy := *m
				copy.Runtime = runtime
				manager = &copy
			} else if !strings.Contains(err.Error(), "was not found in the local registry") {
				return err
			}
		}
		return manager.syncLocalMCPUnlocked(ctx, sandboxID)
	})
}

func (m *Manager) syncLocalMCPUnlocked(ctx context.Context, sandboxID string) error {
	if m == nil {
		return fmt.Errorf("sync local MCP: local MCP manager is required")
	}
	if m.Runtime == nil {
		return fmt.Errorf("sync local MCP: sandbox runtime is required")
	}

	registryPath := config.MCPServersRegistryPath()
	registry, err := localmcp.LoadRegistry(registryPath)
	if err != nil {
		return fmt.Errorf("load local MCP registry: %w", err)
	}
	endpoints, err := localmcp.ReservedEndpoints(registry)
	if err != nil {
		return fmt.Errorf("validate local MCP registry: %w", err)
	}

	if len(endpoints) == 0 {
		if err := syncLocalMCPRegistry(ctx, m.Runtime, sandboxID, registryPath, false); err != nil {
			return err
		}
		return m.reconcileLocalMCPPolicy(ctx, sandboxID, endpoints)
	}

	snapshotPath, cleanup, err := snapshotLocalMCPRegistry(registry)
	if err != nil {
		return err
	}
	defer cleanup()

	if err := m.reconcileLocalMCPPolicy(ctx, sandboxID, endpoints); err != nil {
		return err
	}
	return syncLocalMCPRegistry(ctx, m.Runtime, sandboxID, snapshotPath, true)
}

func snapshotLocalMCPRegistry(registry localmcp.Registry) (string, func(), error) {
	tempDir, err := os.MkdirTemp("", "nemocua-local-mcp-registry-*")
	if err != nil {
		return "", nil, fmt.Errorf("create local MCP registry snapshot directory: %w", err)
	}
	cleanup := func() {
		_ = os.RemoveAll(tempDir)
	}
	snapshotPath := filepath.Join(tempDir, "servers.yaml")
	if err := localmcp.SaveRegistry(snapshotPath, registry); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("save local MCP registry snapshot: %w", err)
	}
	return snapshotPath, cleanup, nil
}

func syncLocalMCPRegistry(ctx context.Context, runtime localMCPRegistryRuntime, sandboxID, registryPath string, hasServers bool) error {
	if runtime == nil {
		return fmt.Errorf("sync local MCP registry: sandbox runtime is required")
	}

	if !hasServers {
		if _, err := runtime.Run(ctx, "sandbox", "exec", "-n", sandboxID, "--no-tty", "--timeout", "20", "--", "rm", "-f", sandboxLocalMCPRegistryPath); err != nil {
			return fmt.Errorf("remove sandbox local MCP registry: %w", err)
		}
		return nil
	}

	if _, err := runtime.Run(ctx, "sandbox", "exec", "-n", sandboxID, "--no-tty", "--timeout", "20", "--", "mkdir", "-p", "/sandbox/.nemocua/mcp"); err != nil {
		return fmt.Errorf("create sandbox local MCP registry directory: %w", err)
	}
	if _, err := runtime.Run(ctx, "sandbox", "upload", sandboxID, registryPath, sandboxLocalMCPRegistryPath); err != nil {
		return fmt.Errorf("upload local MCP registry: %w", err)
	}
	return nil
}
