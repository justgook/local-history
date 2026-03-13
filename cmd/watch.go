package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/justgook/local-history/internal/tui"
	"github.com/justgook/local-history/internal/watchsession"
	"github.com/spf13/cobra"
)

var watchTUI bool

func init() {
	rootCmd.AddCommand(watchCmd)
	watchCmd.Flags().BoolVar(&watchTUI, "tui", false, "run watch mode with terminal UI")
}

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Watch the project and create automatic snapshots",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, err := newSnapshotService()
		if err != nil {
			return err
		}

		session, err := watchsession.NewWatcherSession(service.Git.RootDir, service.Ignore, service, currentConfig().Debounce)
		if err != nil {
			return err
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		if watchTUI {
			return tui.RunWatch(ctx, session, service.Git)
		}

		runErr := make(chan error, 1)
		go func() {
			runErr <- session.Run(ctx)
		}()

		for {
			select {
			case event, ok := <-session.Events():
				if !ok {
					select {
					case err := <-runErr:
						return err
					default:
						return nil
					}
				}

				switch event.Type {
				case watchsession.EventWatching:
					fmt.Fprintln(cmd.OutOrStdout(), "watching project...")
				case watchsession.EventChangeDetected:
					fmt.Fprintln(cmd.OutOrStdout(), "change detected")
				case watchsession.EventSnapshotCreated:
					fmt.Fprintf(cmd.OutOrStdout(), "snapshot created: %d files changed\n", event.Result.ChangedFileCount)
				case watchsession.EventSnapshotSkipped:
					fmt.Fprintln(cmd.OutOrStdout(), "no changes to snapshot")
				case watchsession.EventSnapshotFailed:
					fmt.Fprintf(cmd.ErrOrStderr(), "watch snapshot failed: %v\n", event.Err)
				}
			case err := <-runErr:
				return err
			}
		}
	},
}
