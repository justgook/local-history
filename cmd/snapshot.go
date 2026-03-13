package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(snapshotCmd)
}

var snapshotCmd = &cobra.Command{
	Use:   "snapshot",
	Short: "Create an immediate snapshot of the project",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, err := newSnapshotService()
		if err != nil {
			return err
		}

		result, err := service.SnapshotNow(time.Now())
		if err != nil {
			return err
		}

		if !result.Created {
			fmt.Fprintln(cmd.OutOrStdout(), "no changes to snapshot")
			return nil
		}

		fmt.Fprintf(cmd.OutOrStdout(), "snapshot created: %d files changed\n", result.ChangedFileCount)
		return nil
	},
}
