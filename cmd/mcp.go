// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/localmcp"
	cmcp "github.com/nvidia/nemocua-cli/internal/localmcp/confluence"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Manage local MCP servers",
}

var mcpConfluenceCmd = &cobra.Command{
	Use:   "confluence",
	Short: "Manage the local Confluence MCP server",
}

var mcpConfluenceSetupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Configure the local Confluence MCP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runMCPConfluenceSetup(cmd)
	},
}

var mcpConfluenceStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the local Confluence MCP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		fg, _ := cmd.Flags().GetBool("foreground")
		if fg {
			return runMCPConfluenceForeground(cmd.Context())
		}
		return runMCPConfluenceStart(cmd)
	},
}

var mcpConfluenceStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the local Confluence MCP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runMCPConfluenceStop(cmd)
	},
}

var mcpConfluenceStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show local Confluence MCP server status",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runMCPConfluenceStatus(cmd)
	},
}

var mcpConfluenceServeCmd = &cobra.Command{
	Use:    "_mcp-confluence-serve",
	Short:  "Run the local Confluence MCP server daemon",
	Hidden: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfgPath, _ := cmd.Flags().GetString("mcp-confluence-config")
		if strings.TrimSpace(cfgPath) == "" {
			cfgPath = config.MCPConfluenceConfigPath()
		}
		return cmcp.RunForeground(cmd.Context(), cfgPath)
	},
}

type confluenceSetupPrompter interface {
	PromptSetup() (cmcp.Config, error)
}

type terminalConfluencePrompter struct {
	in  *os.File
	out io.Writer
}

var newConfluenceSetupPrompter = func() confluenceSetupPrompter {
	return terminalConfluencePrompter{in: os.Stdin, out: os.Stdout}
}

func (p terminalConfluencePrompter) PromptSetup() (cmcp.Config, error) {
	if p.in == nil || !term.IsTerminal(int(p.in.Fd())) {
		return cmcp.Config{}, fmt.Errorf("interactive terminal required for Confluence MCP setup")
	}
	if p.out == nil {
		p.out = io.Discard
	}

	reader := bufio.NewReader(p.in)
	siteURL, err := p.promptLine(reader, "Confluence site URL: ")
	if err != nil {
		return cmcp.Config{}, err
	}
	email, err := p.promptLine(reader, "Confluence email: ")
	if err != nil {
		return cmcp.Config{}, err
	}
	if _, err := fmt.Fprint(p.out, "Confluence API token: "); err != nil {
		return cmcp.Config{}, err
	}
	token, err := term.ReadPassword(int(p.in.Fd()))
	if err != nil {
		return cmcp.Config{}, fmt.Errorf("read Confluence API token: %w", err)
	}
	if _, err := fmt.Fprintln(p.out); err != nil {
		return cmcp.Config{}, err
	}

	return cmcp.Config{
		SiteURL:  siteURL,
		Email:    email,
		APIToken: string(token),
	}, nil
}

func (p terminalConfluencePrompter) promptLine(reader *bufio.Reader, prompt string) (string, error) {
	if _, err := fmt.Fprint(p.out, prompt); err != nil {
		return "", err
	}
	text, err := reader.ReadString('\n')
	if err != nil && len(text) == 0 {
		return "", err
	}
	return strings.TrimSpace(text), nil
}

func runMCPConfluenceSetup(cmd *cobra.Command) error {
	cfg, err := newConfluenceSetupPrompter().PromptSetup()
	if err != nil {
		return err
	}
	cfg.ApplyDefaults()
	registryPath := config.MCPServersRegistryPath()
	registry, err := localmcp.LoadRegistry(registryPath)
	if err != nil {
		return fmt.Errorf("load local MCP registry: %w", err)
	}
	for name, server := range cmcp.RegistryForConfig(cfg).Servers {
		registry.Servers[name] = server
	}
	if err := cmcp.SaveConfig(config.MCPConfluenceConfigPath(), cfg); err != nil {
		return fmt.Errorf("save Confluence MCP config: %w", err)
	}
	if err := localmcp.SaveRegistry(registryPath, registry); err != nil {
		return fmt.Errorf("save local MCP registry: %w", err)
	}
	if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Confluence MCP configured."); err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), "Run nemocua sandbox mcp sync <target> to apply it to an existing sandbox.")
	return err
}

func runMCPConfluenceStart(cmd *cobra.Command) error {
	sup := newConfluenceSupervisor()
	alreadyRunning := sup.IsRunning()
	if err := sup.EnsureRunning(); err != nil {
		return fmt.Errorf("start Confluence MCP: %w", err)
	}
	if alreadyRunning {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "Confluence MCP already running.")
		return err
	}
	_, err := fmt.Fprintln(cmd.OutOrStdout(), "Confluence MCP running.")
	return err
}

func runMCPConfluenceStop(cmd *cobra.Command) error {
	sup := newConfluenceSupervisor()
	wasRunning := sup.IsRunning()
	if err := sup.Stop(); err != nil {
		return fmt.Errorf("stop Confluence MCP: %w", err)
	}

	switch {
	case wasRunning && !sup.IsRunning():
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "Confluence MCP stopped.")
		return err
	case !wasRunning:
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "Confluence MCP is not running.")
		return err
	default:
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "Confluence MCP may still be running.")
		return err
	}
}

type confluenceSupervisor interface {
	IsRunning() bool
	EnsureRunning() error
	Stop() error
	Status() (cmcp.StatusInfo, error)
}

var newConfluenceSupervisor = func() confluenceSupervisor {
	return cmcp.Supervisor{
		ConfigPath: config.MCPConfluenceConfigPath(),
		PIDPath:    config.MCPConfluencePIDPath(),
		LogPath:    config.MCPConfluenceLogPath(),
		ListenAddr: cmcp.DefaultListen,
	}
}

func runMCPConfluenceStatus(cmd *cobra.Command) error {
	sup := newConfluenceSupervisor()
	info, err := sup.Status()
	if err != nil {
		return fmt.Errorf("confluence MCP status: %w", err)
	}
	if wantJSON() {
		return writeJSON(cmd.OutOrStdout(), info)
	}

	status := "stopped"
	if info.Healthy {
		status = fmt.Sprintf("running (PID %d)", info.PID)
	}
	out := cmd.OutOrStdout()
	if _, err := fmt.Fprintf(out, "Status: %s\n", status); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Listen: %s\n", info.Listen); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Public URL: %s\n", info.PublicURL); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Site URL: %s\n", info.SiteURL); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Credentials: %t\n", info.Configured); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Discovery: local MCP registry at "+config.MCPServersRegistryPath()+"; NVLumina image support may be required")
	return err
}

func runMCPConfluenceForeground(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return cmcp.RunForeground(ctx, config.MCPConfluenceConfigPath())
}

func init() {
	mcpConfluenceStartCmd.Flags().Bool("foreground", false, "Run Confluence MCP in the foreground")
	mcpConfluenceServeCmd.Flags().String("mcp-confluence-config", config.MCPConfluenceConfigPath(), "Path to Confluence MCP config")

	mcpConfluenceCmd.AddCommand(mcpConfluenceSetupCmd)
	mcpConfluenceCmd.AddCommand(mcpConfluenceStartCmd)
	mcpConfluenceCmd.AddCommand(mcpConfluenceStopCmd)
	mcpConfluenceCmd.AddCommand(mcpConfluenceStatusCmd)

	mcpCmd.AddCommand(mcpConfluenceCmd)
	rootCmd.AddCommand(mcpCmd)
	rootCmd.AddCommand(mcpConfluenceServeCmd)
}
