// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package managedgateway

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nvidia/nemocua-cli/internal/openshell"
)

// CommandRuntime is the common OpenShell command surface wrapped by a managed
// gateway scope.
type CommandRuntime interface {
	Run(context.Context, ...string) (openshell.Result, error)
}

type binaryRuntime interface {
	EnsureBinary(context.Context) (string, error)
}

type compatibilityRuntime interface {
	CurrentCompatibility() openshell.Compatibility
}

// ScopedRuntime forces every command through one managed gateway and,
// optionally, one workspace.
type ScopedRuntime struct {
	base      CommandRuntime
	name      string
	endpoint  string
	workspace string
}

func NewScopedRuntime(base CommandRuntime, manifest Manifest, workspace string) (*ScopedRuntime, error) {
	if base == nil {
		return nil, errors.New("managed gateway runtime is required")
	}
	name := strings.TrimSpace(manifest.Name)
	endpoint := strings.TrimSpace(manifest.Endpoint)
	if name == "" || endpoint == "" {
		return nil, errors.New("managed gateway identity is incomplete")
	}
	return &ScopedRuntime{base: base, name: name, endpoint: endpoint, workspace: strings.TrimSpace(workspace)}, nil
}

func (r *ScopedRuntime) ManagedGatewayIdentity() (string, string) {
	return r.name, r.endpoint
}

func (r *ScopedRuntime) CurrentCompatibility() openshell.Compatibility {
	if runtime, ok := r.base.(compatibilityRuntime); ok {
		return runtime.CurrentCompatibility()
	}
	return openshell.Compatibility{}
}

func (r *ScopedRuntime) EnsureBinary(ctx context.Context) (string, error) {
	if runtime, ok := r.base.(binaryRuntime); ok {
		return runtime.EnsureBinary(ctx)
	}
	return "", errors.New("managed OpenShell runtime cannot ensure its binary")
}

func (r *ScopedRuntime) Run(ctx context.Context, args ...string) (openshell.Result, error) {
	scoped, err := r.bindArgs(args)
	if err != nil {
		return openshell.Result{}, err
	}
	return r.base.Run(ctx, scoped...)
}

func (r *ScopedRuntime) bindArgs(args []string) ([]string, error) {
	remaining := make([]string, 0, len(args))
	var gatewayName, gatewayEndpoint, workspace string
	var hasGatewayName, hasGatewayEndpoint, hasWorkspace bool
	for idx := 0; idx < len(args); idx++ {
		flag := args[idx]
		if flag != "--gateway" && flag != "--gateway-endpoint" && flag != "--workspace" {
			remaining = append(remaining, flag)
			continue
		}
		if idx+1 >= len(args) {
			return nil, fmt.Errorf("%s requires a value", flag)
		}
		value := strings.TrimSpace(args[idx+1])
		idx++
		if value == "" {
			return nil, fmt.Errorf("%s requires a non-empty value", flag)
		}
		switch flag {
		case "--gateway":
			if hasGatewayName && gatewayName != value {
				return nil, errors.New("OpenShell command contains conflicting gateway names")
			}
			gatewayName, hasGatewayName = value, true
		case "--gateway-endpoint":
			if hasGatewayEndpoint && gatewayEndpoint != value {
				return nil, errors.New("OpenShell command contains conflicting gateway endpoints")
			}
			gatewayEndpoint, hasGatewayEndpoint = value, true
		case "--workspace":
			if hasWorkspace && workspace != value {
				return nil, errors.New("OpenShell command contains conflicting workspaces")
			}
			workspace, hasWorkspace = value, true
		}
	}

	if hasGatewayName != hasGatewayEndpoint {
		return nil, errors.New("OpenShell command contains an incomplete gateway scope")
	}
	if hasGatewayName && (gatewayName != r.name || gatewayEndpoint != r.endpoint) {
		return nil, errors.New("OpenShell command gateway scope conflicts with the managed manifest")
	}
	if r.workspace != "" && hasWorkspace && workspace != r.workspace {
		return nil, errors.New("OpenShell command workspace conflicts with the managed sandbox record")
	}
	if r.workspace != "" {
		workspace, hasWorkspace = r.workspace, true
	}

	bound := make([]string, 0, len(remaining)+6)
	bound = append(bound, "--gateway", r.name, "--gateway-endpoint", r.endpoint)
	if hasWorkspace {
		bound = append(bound, "--workspace", workspace)
	}
	bound = append(bound, remaining...)
	return bound, nil
}

// BoundRuntime preserves the full OpenShell runtime surface while forcing all
// commands and sandbox creation through a managed gateway scope.
type BoundRuntime struct {
	base     *openshell.Runtime
	scoped   *ScopedRuntime
	manifest Manifest
}

func NewBoundRuntime(base *openshell.Runtime, manifest Manifest, workspace string) (*BoundRuntime, error) {
	scoped, err := NewScopedRuntime(base, manifest, workspace)
	if err != nil {
		return nil, err
	}
	return &BoundRuntime{base: base, scoped: scoped, manifest: manifest}, nil
}

func (r *BoundRuntime) ManagedGatewayIdentity() (string, string) {
	return r.scoped.ManagedGatewayIdentity()
}

func (r *BoundRuntime) ForWorkspace(workspace string) (*ScopedRuntime, error) {
	return NewScopedRuntime(r.base, r.manifest, workspace)
}

func (r *BoundRuntime) CurrentCompatibility() openshell.Compatibility {
	return r.base.CurrentCompatibility()
}

func (r *BoundRuntime) EnsureBinary(ctx context.Context) (string, error) {
	return r.base.EnsureBinary(ctx)
}

func (r *BoundRuntime) EnsureGatewayBinary(ctx context.Context) (string, error) {
	return r.base.EnsureGatewayBinary(ctx)
}

func (r *BoundRuntime) EnsureSandboxBinary(ctx context.Context, architecture string) (string, error) {
	return r.base.EnsureSandboxBinary(ctx, architecture)
}

func (r *BoundRuntime) Run(ctx context.Context, args ...string) (openshell.Result, error) {
	return r.scoped.Run(ctx, args...)
}

func (r *BoundRuntime) CreateSandboxOwnedWithEnv(ctx context.Context, id, packagePath string, env, labels map[string]string) (openshell.Result, error) {
	name, endpoint := r.scoped.ManagedGatewayIdentity()
	workspace := r.scoped.workspace
	if workspace == "" {
		workspace = "default"
	}
	return r.base.CreateSandboxOwnedAtGatewayWithEnv(ctx, name, endpoint, workspace, id, packagePath, env, labels)
}
