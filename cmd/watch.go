package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/justgook/local-history/internal/debounce"
	"github.com/justgook/local-history/internal/watcher"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(watchCmd)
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

		watcherInstance, err := watcher.New(service.Git.RootDir, service.Ignore)
		if err != nil {
			return err
		}
		defer watcherInstance.Close()

		fmt.Fprintln(cmd.OutOrStdout(), "watching project...")

		var runMu sync.Mutex
		var stateMu sync.Mutex
		pendingSignal := false
		debouncer := debounce.New(currentConfig().Debounce, func() {
			runMu.Lock()
			defer runMu.Unlock()

			stateMu.Lock()
			pendingSignal = false
			stateMu.Unlock()

			result, err := service.SnapshotNow(time.Now())
			if err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "watch snapshot failed: %v\n", err)
				return
			}
			if !result.Created {
				fmt.Fprintln(cmd.OutOrStdout(), "no changes to snapshot")
				return
			}

			fmt.Fprintf(cmd.OutOrStdout(), "snapshot created: %d files changed\n", result.ChangedFileCount)
		})
		defer debouncer.Stop()

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(sigCh)

		for {
			select {
			case event, ok := <-watcherInstance.Events():
				if !ok {
					return nil
				}
				_ = event
				stateMu.Lock()
				if !pendingSignal {
					fmt.Fprintln(cmd.OutOrStdout(), "change detected")
					pendingSignal = true
				}
				stateMu.Unlock()
				debouncer.Trigger()
			case err, ok := <-watcherInstance.Errors():
				if !ok {
					return nil
				}
				return err
			case <-sigCh:
				return nil
			}
		}
	},
}
