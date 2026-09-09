// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package sandboxcfg

import (
	"context"
	"fmt"
	"strings"

	"github.com/nvidia/nemocua-cli/internal/openshell"
)

const (
	DefaultToolServerBaseHost = "services-vm"
	ConfigPath                = "/app/config/config.toml"
	ServiceTLSCAPath          = "/app/config/nemocua-service-ca.pem"
)

type ToolServerTransport struct {
	ComputerUseScheme string
	BrowserUseScheme  string
	TerminalUseScheme string
	TLSCAFile         string
}

type Runtime interface {
	Run(context.Context, ...string) (openshell.Result, error)
}

func SetSandboxToolServers(ctx context.Context, runtime Runtime, sandboxID, host, authHeader, authToken string) error {
	return SetSandboxToolServersWithTransport(ctx, runtime, sandboxID, host, authHeader, authToken, ToolServerTransport{
		ComputerUseScheme: "http",
		BrowserUseScheme:  "https",
		TerminalUseScheme: "https",
	})
}

func SetSandboxToolServersWithTransport(ctx context.Context, runtime Runtime, sandboxID, host, authHeader, authToken string, transport ToolServerTransport) error {
	if runtime == nil {
		return fmt.Errorf("sandbox runtime is required")
	}
	script := BuildToolServersRewriteScriptWithTransport(host, authHeader, authToken, transport)
	result, err := runtime.Run(
		ctx,
		"sandbox", "exec",
		"-n", sandboxID,
		"--no-tty",
		"--timeout", "10",
		"--",
		"sh", "-lc", script,
	)
	if err != nil {
		return fmt.Errorf("rewrite sandbox config for %s: %w", sandboxID, err)
	}
	if !strings.Contains(result.Stdout, fmt.Sprintf(`base_host = "%s"`, host)) {
		return fmt.Errorf("sandbox %s config rewrite did not confirm base_host %q", sandboxID, host)
	}
	return nil
}

func SetSandboxParserEnabled(ctx context.Context, runtime Runtime, sandboxID string, enabled bool) error {
	if runtime == nil {
		return fmt.Errorf("sandbox runtime is required")
	}
	script := BuildParserEnabledRewriteScript(enabled)
	result, err := runtime.Run(
		ctx,
		"sandbox", "exec",
		"-n", sandboxID,
		"--no-tty",
		"--timeout", "10",
		"--",
		"sh", "-lc", script,
	)
	if err != nil {
		return fmt.Errorf("rewrite sandbox parser config for %s: %w", sandboxID, err)
	}
	want := fmt.Sprintf("enabled = %t", enabled)
	if !strings.Contains(result.Stdout, want) {
		return fmt.Errorf("sandbox %s parser config rewrite did not confirm %q", sandboxID, want)
	}
	return nil
}

func BuildToolServersRewriteScript(host, authHeader, authToken string) string {
	return BuildToolServersRewriteScriptWithTransport(host, authHeader, authToken, ToolServerTransport{
		ComputerUseScheme: "http",
		BrowserUseScheme:  "https",
		TerminalUseScheme: "https",
	})
}

func BuildToolServersRewriteScriptWithTransport(host, authHeader, authToken string, transport ToolServerTransport) string {
	if strings.TrimSpace(transport.ComputerUseScheme) == "" {
		transport.ComputerUseScheme = "http"
	}
	if strings.TrimSpace(transport.BrowserUseScheme) == "" {
		transport.BrowserUseScheme = "https"
	}
	if strings.TrimSpace(transport.TerminalUseScheme) == "" {
		transport.TerminalUseScheme = "https"
	}
	quotedHost := shellQuote(host)
	quotedAuthHeader := shellQuote(authHeader)
	quotedAuthToken := shellQuote(authToken)
	quotedComputerScheme := shellQuote(transport.ComputerUseScheme)
	quotedBrowserScheme := shellQuote(transport.BrowserUseScheme)
	quotedTerminalScheme := shellQuote(transport.TerminalUseScheme)
	quotedCAFile := shellQuote(transport.TLSCAFile)
	quotedPath := shellQuote(ConfigPath)
	return fmt.Sprintf(`set -eu; config=%s; tmp=$(mktemp); awk -v host=%s -v auth_header=%s -v auth_token=%s -v computer_scheme=%s -v browser_scheme=%s -v terminal_scheme=%s -v ca_file=%s 'BEGIN { in_tool_servers=0; updated=0; wrote_auth=0 } function write_transport() { print "base_host = \"" host "\""; print "computer_use_scheme = \"" computer_scheme "\""; print "browser_use_scheme = \"" browser_scheme "\""; print "terminal_use_scheme = \"" terminal_scheme "\""; if (ca_file != "") print "tls_ca_file = \"" ca_file "\"" } function write_auth() { if (auth_token != "") { print "auth_header = \"" auth_header "\""; print "auth_token = \"" auth_token "\"" }; wrote_auth=1 } /^\[/ { if (in_tool_servers && !wrote_auth) write_auth(); in_tool_servers = ($0 == "[tool_servers]") } { if (in_tool_servers && $0 ~ /^base_host[[:space:]]*=/) { write_transport(); updated=1; next } if (in_tool_servers && $0 ~ /^(computer_use_scheme|browser_use_scheme|terminal_use_scheme|tls_ca_file|auth_header|auth_token)[[:space:]]*=/) next; if (in_tool_servers && !wrote_auth && $0 ~ /^[[:space:]]*$/) write_auth(); print } END { if (!updated) exit 11; if (in_tool_servers && !wrote_auth) write_auth() }' "$config" > "$tmp"; mv "$tmp" "$config"; grep '^base_host = ' "$config"`, quotedPath, quotedHost, quotedAuthHeader, quotedAuthToken, quotedComputerScheme, quotedBrowserScheme, quotedTerminalScheme, quotedCAFile)
}

func BuildParserEnabledRewriteScript(enabled bool) string {
	quotedPath := shellQuote(ConfigPath)
	return fmt.Sprintf(`set -eu; config=%s; tmp=$(mktemp); awk -v enabled=%t 'BEGIN { in_parser=0; section_found=0; updated=0 } /^\[/ { if (in_parser && !updated) { print "enabled = " enabled; updated=1 } in_parser = ($0 == "[parser]"); if (in_parser) section_found=1 } { if (in_parser && $0 ~ /^enabled[[:space:]]*=/) { print "enabled = " enabled; updated=1; next } print } END { if (!section_found) { print ""; print "[parser]"; print "enabled = " enabled } else if (in_parser && !updated) { print "enabled = " enabled } }' "$config" > "$tmp"; mv "$tmp" "$config"; awk 'BEGIN { in_parser=0 } /^\[/ { in_parser = ($0 == "[parser]") } in_parser && /^enabled[[:space:]]*=/ { print; exit }' "$config"`, quotedPath, enabled)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}
