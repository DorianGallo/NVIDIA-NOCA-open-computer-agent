package cmd

import (
	"errors"

	"github.com/spf13/cobra"
)

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Clear stored credentials",
	RunE: func(cmd *cobra.Command, args []string) error {
		return errors.New("nemocua logout: not implemented")
	},
}

func init() {
	rootCmd.AddCommand(logoutCmd)
}
