package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(logCmd)
}

var logCmd = &cobra.Command{
	Use:   "log",
	Short: "Show snapshot and checkpoint history",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newGitClient()
		if err != nil {
			return err
		}

		commits, err := client.Log()
		if err != nil {
			return err
		}
		if len(commits) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "no history yet")
			return nil
		}

		for _, commit := range commits {
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s\n", shortHash(commit.Hash), commit.Timestamp.UTC().Format("2006-01-02T15:04:05Z"), commit.Message)
		}

		return nil
	},
}
