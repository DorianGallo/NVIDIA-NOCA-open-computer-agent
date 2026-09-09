// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/localmcp"
	cmcp "github.com/nvidia/nemocua-cli/internal/localmcp/confluence"
)

func TestMCPConfluenceSetupWritesConfigAndRegistry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldPrompter := newConfluenceSetupPrompter
	t.Cleanup(func() { newConfluenceSetupPrompter = oldPrompter })
	newConfluenceSetupPrompter = func() confluenceSetupPrompter {
		return fakeConfluencePrompter{cfg: cmcp.Config{SiteURL: "https://example.atlassian.net/wiki", Email: "user@example.com", APIToken: "secret"}}
	}
	var out bytes.Buffer
	cmd := *mcpConfluenceSetupCmd
	cmd.SetOut(&out)

	if err := runMCPConfluenceSetup(&cmd); err != nil {
		t.Fatalf("setup error = %v", err)
	}
	if got, want := out.String(), "Confluence MCP configured.\nRun nemocua sandbox mcp sync <target> to apply it to an existing sandbox.\n"; got != want {
		t.Fatalf("setup output = %q, want %q", got, want)
	}
	loaded, err := cmcp.LoadConfig(config.MCPConfluenceConfigPath())
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if loaded.APIToken != "secret" || loaded.ClientToken == "" {
		t.Fatalf("loaded config = %+v", loaded)
	}
	reg, err := localmcp.LoadRegistry(config.MCPServersRegistryPath())
	if err != nil {
		t.Fatalf("LoadRegistry() error = %v", err)
	}
	if reg.Servers["confluence"].Authorization != "Bearer "+loaded.ClientToken {
		t.Fatalf("registry = %+v", reg)
	}
}

func TestMCPConfluenceSetupPreservesExistingRegistryServers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	registryPath := config.MCPServersRegistryPath()
	existing := localmcp.Registry{Servers: map[string]localmcp.RegistryServer{
		"github": {
			URL:           "http://host.openshell.internal:8092/mcp",
			Authorization: "Bearer github-token",
		},
	}}
	if err := localmcp.SaveRegistry(registryPath, existing); err != nil {
		t.Fatalf("SaveRegistry() error = %v", err)
	}

	oldPrompter := newConfluenceSetupPrompter
	t.Cleanup(func() { newConfluenceSetupPrompter = oldPrompter })
	newConfluenceSetupPrompter = func() confluenceSetupPrompter {
		return fakeConfluencePrompter{cfg: cmcp.Config{
			SiteURL:  "https://example.atlassian.net/wiki",
			Email:    "user@example.com",
			APIToken: "secret",
		}}
	}
	var out bytes.Buffer
	cmd := *mcpConfluenceSetupCmd
	cmd.SetOut(&out)

	if err := runMCPConfluenceSetup(&cmd); err != nil {
		t.Fatalf("setup error = %v", err)
	}
	if got, want := out.String(), "Confluence MCP configured.\nRun nemocua sandbox mcp sync <target> to apply it to an existing sandbox.\n"; got != want {
		t.Fatalf("setup output = %q, want %q", got, want)
	}

	reg, err := localmcp.LoadRegistry(registryPath)
	if err != nil {
		t.Fatalf("LoadRegistry() error = %v", err)
	}
	if got := reg.Servers["github"]; got != existing.Servers["github"] {
		t.Fatalf("github registry entry = %+v, want %+v", got, existing.Servers["github"])
	}
	if _, ok := reg.Servers["confluence"]; !ok {
		t.Fatalf("registry = %+v, want confluence entry", reg)
	}
}

func TestMCPConfluenceStatusRedactsTokens(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfg := cmcp.Config{SiteURL: "https://example.atlassian.net/wiki", Email: "user@example.com", APIToken: "secret", ClientToken: "client", Listen: "127.0.0.1:1", PublicURL: "http://host.openshell.internal:1/mcp"}
	if err := cmcp.SaveConfig(config.MCPConfluenceConfigPath(), cfg); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	var out bytes.Buffer
	cmd := mcpConfluenceStatusCmd
	oldOut := cmd.OutOrStdout()
	t.Cleanup(func() { cmd.SetOut(oldOut) })
	cmd.SetOut(&out)
	if err := runMCPConfluenceStatus(cmd); err != nil {
		t.Fatalf("status error = %v", err)
	}
	text := out.String()
	if strings.Contains(text, "secret") || strings.Contains(text, "client") {
		t.Fatalf("status leaked token: %s", text)
	}
	if !strings.Contains(text, "https://example.atlassian.net/wiki") {
		t.Fatalf("status missing site URL: %s", text)
	}
	if !strings.Contains(text, "NVLumina image support may be required") {
		t.Fatalf("status missing discovery support note: %s", text)
	}
}

func TestMCPConfluenceStatusSucceedsWithoutSetup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out bytes.Buffer
	cmd := mcpConfluenceStatusCmd
	oldOut := cmd.OutOrStdout()
	t.Cleanup(func() { cmd.SetOut(oldOut) })
	cmd.SetOut(&out)
	if err := runMCPConfluenceStatus(cmd); err != nil {
		t.Fatalf("status error = %v", err)
	}
	if !strings.Contains(out.String(), "Credentials: false") {
		t.Fatalf("status output = %s", out.String())
	}
}

func TestMCPConfluenceStopReportsNotRunning(t *testing.T) {
	supervisor := &fakeConfluenceSupervisor{running: []bool{false}}
	out := runMCPConfluenceStopWithSupervisor(t, supervisor)
	if !supervisor.stopCalled {
		t.Fatal("Stop was not called")
	}
	if !strings.Contains(out, "is not running") {
		t.Fatalf("stop output = %s", out)
	}
}

func TestMCPConfluenceStopReportsStopped(t *testing.T) {
	supervisor := &fakeConfluenceSupervisor{running: []bool{true, false}}
	out := runMCPConfluenceStopWithSupervisor(t, supervisor)
	if !supervisor.stopCalled {
		t.Fatal("Stop was not called")
	}
	if !strings.Contains(out, "stopped") {
		t.Fatalf("stop output = %s", out)
	}
}

func TestMCPConfluenceStopWarnsWhenStillRunning(t *testing.T) {
	supervisor := &fakeConfluenceSupervisor{running: []bool{true, true}}
	out := runMCPConfluenceStopWithSupervisor(t, supervisor)
	if !supervisor.stopCalled {
		t.Fatal("Stop was not called")
	}
	if !strings.Contains(out, "may still be running") {
		t.Fatalf("stop output = %s", out)
	}
}

func runMCPConfluenceStopWithSupervisor(t *testing.T, supervisor *fakeConfluenceSupervisor) string {
	t.Helper()
	oldSupervisor := newConfluenceSupervisor
	t.Cleanup(func() { newConfluenceSupervisor = oldSupervisor })
	newConfluenceSupervisor = func() confluenceSupervisor {
		return supervisor
	}

	var out bytes.Buffer
	cmd := mcpConfluenceStopCmd
	oldOut := cmd.OutOrStdout()
	t.Cleanup(func() { cmd.SetOut(oldOut) })
	cmd.SetOut(&out)
	if err := runMCPConfluenceStop(cmd); err != nil {
		t.Fatalf("stop error = %v", err)
	}
	return out.String()
}

type fakeConfluencePrompter struct {
	cfg cmcp.Config
	err error
}

func (f fakeConfluencePrompter) PromptSetup() (cmcp.Config, error) {
	return f.cfg, f.err
}

type fakeConfluenceSupervisor struct {
	running    []bool
	stopCalled bool
	stopErr    error
	status     cmcp.StatusInfo
	statusErr  error
}

func (f *fakeConfluenceSupervisor) IsRunning() bool {
	if len(f.running) == 0 {
		return false
	}
	running := f.running[0]
	if len(f.running) > 1 {
		f.running = f.running[1:]
	}
	return running
}

func (f *fakeConfluenceSupervisor) EnsureRunning() error {
	return nil
}

func (f *fakeConfluenceSupervisor) Stop() error {
	f.stopCalled = true
	return f.stopErr
}

func (f *fakeConfluenceSupervisor) Status() (cmcp.StatusInfo, error) {
	return f.status, f.statusErr
}
