// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/nvidia/nemocua-cli/agent_skills"
	"github.com/nvidia/nemocua-cli/internal/agentskill"
	"github.com/spf13/cobra"
)

var agentSkillCmd = &cobra.Command{
	Use:   "agent-skill",
	Short: "Install NeMoCUA Agent Skills",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAgentSkillInstall(cmd)
	},
}

var agentSkillInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install the NeMoCUA CLI skill for local agents",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAgentSkillInstall(cmd)
	},
}

var agentSkillUninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Uninstall the NeMoCUA CLI skill from local agents",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAgentSkillUninstall(cmd)
	},
}

func init() {
	agentSkillCmd.PersistentFlags().String("agent", "all", "agent target (all|codex|claude|agents)")
	agentSkillCmd.PersistentFlags().Bool("dry-run", false, "show changes without writing files")
	agentSkillCmd.AddCommand(agentSkillInstallCmd, agentSkillUninstallCmd)
	rootCmd.AddCommand(agentSkillCmd)
}

func runAgentSkillInstall(cmd *cobra.Command) error {
	agent, dryRun, err := agentSkillFlags(cmd)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	results, err := agentskill.Install(agent_skills.FS, agent_skills.SkillName, home, agent, dryRun)
	if err != nil {
		return err
	}
	return renderAgentSkillResults(cmd.OutOrStdout(), results)
}

func runAgentSkillUninstall(cmd *cobra.Command) error {
	agent, dryRun, err := agentSkillFlags(cmd)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	results, err := agentskill.Uninstall(home, agent, dryRun)
	if err != nil {
		return err
	}
	return renderAgentSkillResults(cmd.OutOrStdout(), results)
}

func agentSkillFlags(cmd *cobra.Command) (agentskill.Agent, bool, error) {
	agentValue, err := stringFlag(cmd, "agent")
	if err != nil {
		return "", false, err
	}
	agent, err := agentskill.ParseAgent(agentValue)
	if err != nil {
		return "", false, err
	}
	dryRun, err := boolFlag(cmd, "dry-run")
	if err != nil {
		return "", false, err
	}
	return agent, dryRun, nil
}

func stringFlag(cmd *cobra.Command, name string) (string, error) {
	for current := cmd; current != nil; current = current.Parent() {
		if flag := current.Flags().Lookup(name); flag != nil {
			return current.Flags().GetString(name)
		}
		if flag := current.PersistentFlags().Lookup(name); flag != nil {
			return current.PersistentFlags().GetString(name)
		}
		if flag := current.InheritedFlags().Lookup(name); flag != nil {
			return current.InheritedFlags().GetString(name)
		}
	}
	return "", fmt.Errorf("flag accessed but not defined: %s", name)
}

func boolFlag(cmd *cobra.Command, name string) (bool, error) {
	for current := cmd; current != nil; current = current.Parent() {
		if flag := current.Flags().Lookup(name); flag != nil {
			return current.Flags().GetBool(name)
		}
		if flag := current.PersistentFlags().Lookup(name); flag != nil {
			return current.PersistentFlags().GetBool(name)
		}
		if flag := current.InheritedFlags().Lookup(name); flag != nil {
			return current.InheritedFlags().GetBool(name)
		}
	}
	return false, fmt.Errorf("flag accessed but not defined: %s", name)
}

type agentSkillResultWriter interface {
	Write([]byte) (int, error)
}

func renderAgentSkillResults(out agentSkillResultWriter, results []agentskill.Result) error {
	for _, result := range results {
		if _, err := fmt.Fprintf(out, "%s %s Skill at %s\n", titleWords(result.Action), titleWords(string(result.Target.Agent)), result.Target.Path); err != nil {
			return err
		}
	}
	return nil
}

func titleWords(value string) string {
	words := strings.Fields(value)
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}
