package cmd

import (
	"errors"

	"github.com/spf13/cobra"
)

var upgradeCmd = &cobra.Command{
	Use:   "upgrade",
	Short: "Self-update to latest version",
	RunE: func(cmd *cobra.Command, args []string) error {
		return errors.New("nemocua upgrade: not implemented")
	},
}

func init() {
	rootCmd.AddCommand(upgradeCmd)
}
