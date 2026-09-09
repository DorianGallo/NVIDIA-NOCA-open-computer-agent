// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package sandbox

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"strconv"
	"strings"

	"github.com/nvidia/nemocua-cli/internal/localmcp"
	"go.yaml.in/yaml/v3"
)

const (
	localMCPHost = "host.openshell.internal"
	localMCPPort = 8091
)

var localMCPClientBinaries = []string{
	"/usr/local/bin/codex*",
	"/usr/local/lib/node_modules/@openai/codex/bin/codex.js",
	"/usr/local/bin/python3",
	"/usr/local/bin/python3.12",
}

type sandboxPolicyFile struct {
	Version          int                      `yaml:"version"`
	FilesystemPolicy any                      `yaml:"filesystem_policy,omitempty"`
	Landlock         any                      `yaml:"landlock,omitempty"`
	Process          any                      `yaml:"process,omitempty"`
	NetworkPolicies  map[string]networkPolicy `yaml:"network_policies"`
}

type networkPolicy struct {
	Name      string            `yaml:"name"`
	Endpoints []networkEndpoint `yaml:"endpoints"`
	Binaries  []networkBinary   `yaml:"binaries"`
}

type networkEndpoint struct {
	Host       string   `yaml:"host"`
	AllowedIPs []string `yaml:"allowed_ips,omitempty"`
	Port       int      `yaml:"port"`
	Protocol   string   `yaml:"protocol,omitempty"`
	Rules      []any    `yaml:"rules,omitempty"`
}

type networkBinary struct {
	Path string `yaml:"path"`
}

func (m *Manager) reconcileLocalMCPPolicy(ctx context.Context, sandboxID string, endpoints []localmcp.ReservedEndpoint) error {
	if m == nil || m.Runtime == nil {
		return fmt.Errorf("read local MCP policy: sandbox runtime is required")
	}
	result, err := m.Runtime.Run(ctx, "policy", "get", sandboxID, "--base")
	if err != nil {
		return fmt.Errorf("read local MCP policy: %w", err)
	}
	policyYAML := extractPolicyYAML(result.Stdout)
	if strings.TrimSpace(policyYAML) == "" {
		return fmt.Errorf("read local MCP policy: empty policy output")
	}

	resolvedIP := ""
	if len(endpoints) > 0 {
		resolvedIP, err = m.resolveLocalMCPHostIP(ctx, sandboxID, endpoints)
		if err != nil {
			return err
		}
	}

	patched, changed, err := patchLocalMCPPolicy([]byte(policyYAML), endpoints, resolvedIP)
	if err != nil {
		return fmt.Errorf("reconcile local MCP policy: %w", err)
	}
	if !changed {
		return nil
	}
	return m.applyLocalMCPPolicy(ctx, sandboxID, patched)
}

func (m *Manager) applyLocalMCPPolicy(ctx context.Context, sandboxID string, policy []byte) error {
	if err := applySandboxPolicy(ctx, m.Runtime, sandboxID, policy, "nemocua-local-mcp-policy-*.yaml"); err != nil {
		return fmt.Errorf("apply local MCP policy: %w", err)
	}
	return nil
}

func (m *Manager) resolveLocalMCPHostIP(ctx context.Context, sandboxID string, endpoints []localmcp.ReservedEndpoint) (string, error) {
	if len(endpoints) == 0 {
		return "", fmt.Errorf("resolve local MCP host: at least one validated endpoint is required")
	}
	host := endpoints[0].Host
	for _, endpoint := range endpoints {
		if endpoint.Port < 1 || endpoint.Port > 65535 {
			return "", fmt.Errorf("resolve local MCP host: endpoint %q port %d is outside 1..65535", endpoint.Name, endpoint.Port)
		}
		if endpoint.Host != host {
			return "", fmt.Errorf("resolve local MCP host: all endpoints must use the same host")
		}
	}
	if m == nil || m.Runtime == nil {
		return "", fmt.Errorf("resolve local MCP host: sandbox runtime is required")
	}

	resolveScript := fmt.Sprintf("import socket; infos=socket.getaddrinfo(%s, %d, type=socket.SOCK_STREAM); print(infos[0][4][0])", strconv.Quote(host), endpoints[0].Port)
	result, err := m.Runtime.Run(ctx, "sandbox", "exec", "-n", sandboxID, "--no-tty", "--timeout", "20", "--", "python3", "-c", resolveScript)
	if err != nil {
		return "", fmt.Errorf("resolve local MCP host %q in sandbox %s: %w", host, sandboxID, err)
	}
	ip, err := firstIP(result.Stdout)
	if err != nil {
		return "", fmt.Errorf("resolve local MCP host %q in sandbox %s: %w", host, sandboxID, err)
	}
	return ip, nil
}

func extractPolicyYAML(output string) string {
	lines := strings.Split(output, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "---" {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return output
}

func patchLocalMCPPolicy(input []byte, endpoints []localmcp.ReservedEndpoint, allowedIP string) ([]byte, bool, error) {
	if len(endpoints) > 0 {
		if _, err := netip.ParseAddr(allowedIP); err != nil {
			return nil, false, fmt.Errorf("local MCP resolved address %q is not an IP: %w", allowedIP, err)
		}
	}

	var document yaml.Node
	if err := yaml.Unmarshal(input, &document); err != nil {
		return nil, false, fmt.Errorf("decode active sandbox policy: %w", err)
	}
	if document.Kind != yaml.DocumentNode || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, false, fmt.Errorf("active sandbox policy root must be a mapping")
	}
	root := document.Content[0]
	networkPoliciesIndex, err := yamlMappingKeyIndex(root, "network_policies")
	if err != nil {
		return nil, false, fmt.Errorf("active sandbox policy root: %w", err)
	}
	var networkPolicies *yaml.Node
	if networkPoliciesIndex >= 0 {
		networkPolicies = root.Content[networkPoliciesIndex+1]
		if networkPolicies.Kind != yaml.MappingNode {
			return nil, false, fmt.Errorf("active sandbox policy network_policies must be a mapping")
		}
	}

	localMCPIndex := -1
	if networkPolicies != nil {
		localMCPIndex, err = yamlMappingKeyIndex(networkPolicies, "allow_local_mcp")
		if err != nil {
			return nil, false, fmt.Errorf("active sandbox policy network_policies: %w", err)
		}
	}

	if len(endpoints) == 0 {
		if localMCPIndex < 0 {
			return input, false, nil
		}
		networkPolicies.Content = append(networkPolicies.Content[:localMCPIndex], networkPolicies.Content[localMCPIndex+2:]...)
	} else {
		desired := newLocalMCPNetworkPolicy(endpoints, allowedIP)
		var desiredNode yaml.Node
		if err := desiredNode.Encode(desired); err != nil {
			return nil, false, fmt.Errorf("encode active sandbox policy allow_local_mcp: %w", err)
		}

		if localMCPIndex >= 0 {
			equal, err := yamlNodesSemanticallyEqual(networkPolicies.Content[localMCPIndex+1], &desiredNode)
			if err != nil {
				return nil, false, fmt.Errorf("compare active sandbox policy allow_local_mcp: %w", err)
			}
			if equal {
				return input, false, nil
			}
			networkPolicies.Content[localMCPIndex+1] = &desiredNode
		} else {
			if networkPolicies == nil {
				networkPolicies = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				root.Content = append(root.Content,
					&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "network_policies"},
					networkPolicies,
				)
			}
			networkPolicies.Content = append(networkPolicies.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "allow_local_mcp"},
				&desiredNode,
			)
		}
	}

	output, err := yaml.Marshal(&document)
	if err != nil {
		return nil, false, fmt.Errorf("encode active sandbox policy: %w", err)
	}
	return output, true, nil
}

func newLocalMCPNetworkPolicy(endpoints []localmcp.ReservedEndpoint, allowedIP string) networkPolicy {
	desiredEndpoints := make([]networkEndpoint, 0, len(endpoints))
	for _, endpoint := range endpoints {
		desiredEndpoints = append(desiredEndpoints, networkEndpoint{
			Host:       endpoint.Host,
			AllowedIPs: []string{allowedIP},
			Port:       endpoint.Port,
		})
	}
	desiredBinaries := make([]networkBinary, 0, len(localMCPClientBinaries))
	for _, path := range localMCPClientBinaries {
		desiredBinaries = append(desiredBinaries, networkBinary{Path: path})
	}
	return networkPolicy{
		Name:      "local-mcp",
		Endpoints: desiredEndpoints,
		Binaries:  desiredBinaries,
	}
}

func yamlMappingKeyIndex(mapping *yaml.Node, key string) (int, error) {
	index := -1
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Kind == yaml.ScalarNode && mapping.Content[i].Value == key {
			if index >= 0 {
				return -1, fmt.Errorf("duplicate key %q", key)
			}
			index = i
		}
	}
	return index, nil
}

func yamlNodesSemanticallyEqual(left, right *yaml.Node) (bool, error) {
	var leftValue, rightValue any
	if err := left.Decode(&leftValue); err != nil {
		return false, err
	}
	if err := right.Decode(&rightValue); err != nil {
		return false, err
	}
	return reflect.DeepEqual(leftValue, rightValue), nil
}

func firstIP(output string) (string, error) {
	for _, field := range strings.Fields(output) {
		if ip := net.ParseIP(field); ip != nil {
			return ip.String(), nil
		}
	}
	return "", fmt.Errorf("no IP address found in %q", strings.TrimSpace(output))
}
