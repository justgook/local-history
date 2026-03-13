package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(initCmd)
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize the local history repository",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newGitClient()
		if err != nil {
			return err
		}

		if err := client.InitRepo(); err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "initialized local history in %s\n", currentConfig().HistoryDir)
		return nil
	},
}
