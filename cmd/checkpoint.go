package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(checkpointCmd)
}

var checkpointCmd = &cobra.Command{
	Use:   "checkpoint <message>",
	Short: "Create a named checkpoint commit",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		service, err := newSnapshotService()
		if err != nil {
			return err
		}

		message := strings.Join(args, " ")
		result, err := service.Checkpoint(message)
		if err != nil {
			return err
		}

		if !result.Created {
			fmt.Fprintln(cmd.OutOrStdout(), "no changes to checkpoint")
			return nil
		}

		fmt.Fprintf(cmd.OutOrStdout(), "checkpoint created: %s\n", strings.TrimPrefix(result.CommitMessage, "checkpoint: "))
		return nil
	},
}
