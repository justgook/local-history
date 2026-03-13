package cmd

import (
	"fmt"
	"time"

	appconfig "github.com/justgook/local-history/internal/config"

	"github.com/spf13/cobra"
)

var (
	configFile string
	loaded     bool
	settings   appconfig.Runtime
	v          = appconfig.New()

	rootCmd = &cobra.Command{
		Use:           "history",
		Short:         "Track local project history in a dedicated Git repo",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if loaded {
				return nil
			}

			usedConfig, err := appconfig.Read(v, configFile)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			settings = appconfig.RuntimeFrom(v, usedConfig)
			loaded = true
			return nil
		},
	}
)

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	rootCmd.PersistentFlags().StringVar(&configFile, "config", "", "config file path")
	rootCmd.PersistentFlags().String("history-dir", ".history", "history repository directory")
	rootCmd.PersistentFlags().Duration("debounce", 10*time.Second, "quiet period before automatic snapshots")

	mustBindFlag("config")
	mustBindFlag("history-dir")
	mustBindFlag("debounce")
}

func mustBindFlag(name string) {
	if err := v.BindPFlag(name, rootCmd.PersistentFlags().Lookup(name)); err != nil {
		panic(err)
	}
}

func notImplemented(name string) error {
	return fmt.Errorf("%s command is not implemented yet", name)
}

func currentConfig() appconfig.Runtime {
	return settings
}
