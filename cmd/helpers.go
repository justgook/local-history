package cmd

import (
	"fmt"
	"os"

	gitclient "github.com/justgook/local-history/internal/git"
	"github.com/justgook/local-history/internal/ignore"
	"github.com/justgook/local-history/internal/snapshot"
)

func newGitClient() (*gitclient.Client, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("determine working directory: %w", err)
	}

	config := currentConfig()
	return gitclient.New(wd, config.HistoryDir), nil
}

func newSnapshotService() (*snapshot.Service, error) {
	client, err := newGitClient()
	if err != nil {
		return nil, err
	}

	return &snapshot.Service{
		Git:    client,
		Ignore: ignore.NewDefaultMatcher(),
	}, nil
}

func shortHash(hash string) string {
	if len(hash) <= 7 {
		return hash
	}
	return hash[:7]
}
