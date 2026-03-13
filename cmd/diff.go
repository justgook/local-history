package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(diffCmd)
}

var diffCmd = &cobra.Command{
	Use:   "diff <commit1> [commit2]",
	Short: "Diff snapshots or compare a snapshot with the working tree",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newGitClient()
		if err != nil {
			return err
		}

		a := args[0]
		var b *string
		if len(args) == 2 {
			b = &args[1]
		}

		output, err := client.Diff(&a, b)
		if err != nil {
			return err
		}
		if output == "" {
			fmt.Fprintln(cmd.OutOrStdout(), "no diff")
			return nil
		}

		fmt.Fprint(cmd.OutOrStdout(), output)
		return nil
	},
}
