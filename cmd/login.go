package cmd

import (
	"errors"

	"github.com/spf13/cobra"
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate with the platform",
	RunE: func(cmd *cobra.Command, args []string) error {
		return errors.New("nemocua login: not implemented")
	},
}

func init() {
	rootCmd.AddCommand(loginCmd)
}
