package config

import (
	"errors"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Runtime struct {
	ConfigFile string
	HistoryDir string
	Debounce   time.Duration
}

func New() *viper.Viper {
	v := viper.New()
	v.SetEnvPrefix("history")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	v.SetDefault("history-dir", ".history")
	v.SetDefault("debounce", "10s")
	return v
}

func Read(v *viper.Viper, configFile string) (string, error) {
	if configFile != "" {
		v.SetConfigFile(configFile)
	} else {
		v.SetConfigName(".history")
		v.AddConfigPath(".")

		homeDir, err := os.UserHomeDir()
		if err == nil && homeDir != "" {
			v.AddConfigPath(homeDir)
			v.AddConfigPath(homeDir + string(os.PathSeparator) + ".config" + string(os.PathSeparator) + "history")
		}
	}

	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) {
			return "", nil
		}
		return "", err
	}

	return v.ConfigFileUsed(), nil
}

func RuntimeFrom(v *viper.Viper, configFile string) Runtime {
	return Runtime{
		ConfigFile: configFile,
		HistoryDir: v.GetString("history-dir"),
		Debounce:   v.GetDuration("debounce"),
	}
}
