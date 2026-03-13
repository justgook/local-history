package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(showCmd)
}

var showCmd = &cobra.Command{
	Use:   "show <commit>",
	Short: "Show metadata for a snapshot or checkpoint",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newGitClient()
		if err != nil {
			return err
		}

		details, err := client.Show(args[0])
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "commit: %s\n", details.Hash)
		fmt.Fprintf(cmd.OutOrStdout(), "time: %s\n", details.Timestamp.UTC().Format("2006-01-02T15:04:05Z"))
		fmt.Fprintf(cmd.OutOrStdout(), "message: %s\n", details.Message)
		if details.StatSummary != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "summary: %s\n", details.StatSummary)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "changed files:")
		if len(details.ChangedFiles) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "(none)")
			return nil
		}
		for _, file := range details.ChangedFiles {
			fmt.Fprintln(cmd.OutOrStdout(), file)
		}

		return nil
	},
}
