package cmd

import (
	"fmt"

	"github.com/nvidia/nemocua-cli/internal/agent_context"
	"github.com/spf13/cobra"
)

var actionsCmd = &cobra.Command{
	Use:   "actions",
	Short: "List supported lightweight action strings",
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), agent_context.ActionsDoc())
		return err
	},
}

func init() {
	rootCmd.AddCommand(actionsCmd)
}
