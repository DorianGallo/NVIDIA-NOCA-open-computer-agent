package cmd

import (
	"errors"

	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "System health check",
	RunE: func(cmd *cobra.Command, args []string) error {
		return errors.New("nemocua status: not implemented")
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
