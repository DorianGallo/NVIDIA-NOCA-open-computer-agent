// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func TestRootCommandHasSubcommands(t *testing.T) {
	expected := []string{
		"version", "login", "logout", "status", "upgrade",
		"task", "sandbox", "router", "actions", "vm", "agent-skill", "tui", "mcp",
	}
	names := make(map[string]bool)
	for _, c := range rootCmd.Commands() {
		names[c.Name()] = true
	}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("root command missing subcommand %q", name)
		}
	}
}

func TestRootHelpHidesCompatibilityCommands(t *testing.T) {
	if !rootCmd.CompletionOptions.HiddenDefaultCmd {
		t.Fatal("Cobra's default completion command should be hidden")
	}
	for _, command := range []*cobra.Command{loginCmd, logoutCmd} {
		if !command.Hidden {
			t.Fatalf("%s command should be hidden", command.Name())
		}
	}

	oldOut := rootCmd.OutOrStdout()
	t.Cleanup(func() { rootCmd.SetOut(oldOut) })
	var stdout strings.Builder
	rootCmd.SetOut(&stdout)
	rootCmd.InitDefaultCompletionCmd()
	if err := rootCmd.Help(); err != nil {
		t.Fatalf("Help() error = %v", err)
	}
	help := stdout.String()
	for _, command := range []string{"completion", "login", "logout"} {
		if strings.Contains(help, "\n  "+command) {
			t.Fatalf("root help exposes hidden command %q:\n%s", command, help)
		}
	}
}

func TestMCPSubcommands(t *testing.T) {
	names := make(map[string]bool)
	for _, c := range mcpCmd.Commands() {
		names[c.Name()] = true
	}
	if !names["confluence"] {
		t.Fatal("mcp command missing confluence subcommand")
	}
	sub := make(map[string]bool)
	for _, c := range mcpConfluenceCmd.Commands() {
		sub[c.Name()] = true
	}
	for _, name := range []string{"setup", "start", "stop", "status"} {
		if !sub[name] {
			t.Fatalf("mcp confluence missing %q", name)
		}
	}
}

func TestHiddenMCPConfluenceServeCommandRegistered(t *testing.T) {
	for _, c := range rootCmd.Commands() {
		if c.Name() == "_mcp-confluence-serve" {
			if !c.Hidden {
				t.Fatal("_mcp-confluence-serve command should be hidden")
			}
			return
		}
	}
	t.Fatal("root command missing hidden _mcp-confluence-serve subcommand")
}

func TestAgentSkillSubcommands(t *testing.T) {
	expected := []string{"install", "uninstall"}
	names := make(map[string]bool)
	for _, c := range agentSkillCmd.Commands() {
		names[c.Name()] = true
	}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("agent-skill command missing subcommand %q", name)
		}
	}
}

func TestTaskSubcommands(t *testing.T) {
	expected := []string{"start", "stop", "status", "logs", "view", "send"}
	names := make(map[string]bool)
	for _, c := range taskCmd.Commands() {
		names[c.Name()] = true
	}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("task command missing subcommand %q", name)
		}
	}
}

func TestSandboxSubcommands(t *testing.T) {
	expected := []string{
		"create", "destroy", "edit", "list", "status",
		"info", "model", "log", "tools",
	}
	names := make(map[string]bool)
	for _, c := range sandboxCmd.Commands() {
		names[c.Name()] = true
	}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("sandbox command missing subcommand %q", name)
		}
	}
}

func TestVMSubcommands(t *testing.T) {
	expected := []string{"create", "add", "list", "remove", "destroy", "dashboard", "credentials", "tunnel"}
	names := make(map[string]bool)
	for _, c := range vmCmd.Commands() {
		names[c.Name()] = true
	}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("vm command missing subcommand %q", name)
		}
	}
	if names["down"] {
		t.Error("vm command should not keep down as an alias")
	}
}

func TestRouterSubcommands(t *testing.T) {
	expected := []string{"start", "stop", "status", "route", "provider", "probe"}
	names := make(map[string]bool)
	for _, c := range routerCmd.Commands() {
		names[c.Name()] = true
	}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("router command missing subcommand %q", name)
		}
	}
}

func TestDefaultAPIKeyEnv(t *testing.T) {
	tests := []struct {
		providerType string
		want         string
	}{
		{"nvidia", "NVIDIA_API_KEY"},
		{"nvcf", "NVCF_API_KEY"},
		{"openai", "OPENAI_API_KEY"},
		{"anthropic", "ANTHROPIC_API_KEY"},
		{"local", ""},
		{"unknown", ""},
	}

	for _, tt := range tests {
		t.Run(tt.providerType, func(t *testing.T) {
			if got := defaultAPIKeyEnv(tt.providerType); got != tt.want {
				t.Fatalf("defaultAPIKeyEnv(%q) = %q, want %q", tt.providerType, got, tt.want)
			}
		})
	}
}

func TestInitConfigReadsNeMoCUAServicesVersionFromEnvironment(t *testing.T) {
	oldCfgFile := cfgFile
	cfgFile = filepath.Join(t.TempDir(), "config.yaml")
	viper.Reset()
	t.Setenv("NEMOCUA_SERVICES_VERSION", "0.0.77")
	t.Cleanup(func() {
		cfgFile = oldCfgFile
		viper.Reset()
	})

	initConfig()

	if got := viper.GetString("nemocua_services_version"); got != "0.0.77" {
		t.Fatalf("nemocua_services_version = %q, want 0.0.77", got)
	}
}

func TestInitConfigSetsServicePackageEndpointDefaults(t *testing.T) {
	oldCfgFile := cfgFile
	cfgFile = filepath.Join(t.TempDir(), "config.yaml")
	viper.Reset()
	t.Setenv("SERVICE_RELEASE_API_URL", "")
	t.Cleanup(func() {
		cfgFile = oldCfgFile
		viper.Reset()
	})

	initConfig()

	if got := viper.GetString("service_release_api_url"); got != defaultServiceReleaseAPIURL {
		t.Fatalf("service_release_api_url = %q, want %q", got, defaultServiceReleaseAPIURL)
	}
}

func TestReadmeMentionsNeMoCUAServicesVersionForBYOVM(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "README.md"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	text := string(data)
	for _, fragment := range []string{
		"nemocua_services_version",
		"If no version is configured, the CLI selects the newest published service release",
		"~/.nemocua/cache/services/",
		"starts the packaged service binaries directly",
	} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("README missing %q", fragment)
		}
	}
}
