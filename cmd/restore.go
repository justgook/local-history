package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/justgook/local-history/internal/ignore"
	"github.com/spf13/cobra"
)

func init() {
	restoreCmd.Flags().String("file", "", "restore only the specified file")
	rootCmd.AddCommand(restoreCmd)
}

var restoreCmd = &cobra.Command{
	Use:   "restore <commit>",
	Short: "Restore the project or a single file from history",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newGitClient()
		if err != nil {
			return err
		}

		filePath, err := cmd.Flags().GetString("file")
		if err != nil {
			return err
		}

		if filePath != "" {
			if err := client.RestoreFile(args[0], filePath); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "restored file: %s\n", filePath)
			return nil
		}

		service, err := newSnapshotService()
		if err != nil {
			return err
		}

		pending, err := service.PendingChanges()
		if err != nil {
			return err
		}
		if len(pending) > 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "Warning: current project contains unsnapshotted changes.")
		}

		confirmed, err := confirmRestore(cmd)
		if err != nil {
			return err
		}
		if !confirmed {
			fmt.Fprintln(cmd.OutOrStdout(), "restore cancelled")
			return nil
		}

		if err := client.Restore(args[0]); err != nil {
			return err
		}
		if err := removePathsMissingFromRevision(service.Git.RootDir, args[0], service.Git, service.Ignore); err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "restored project from %s\n", args[0])
		return nil
	},
}

func confirmRestore(cmd *cobra.Command) (bool, error) {
	if _, err := fmt.Fprint(cmd.OutOrStdout(), "This will overwrite current files. Continue? [y/N] "); err != nil {
		return false, err
	}

	reader := bufio.NewReader(cmd.InOrStdin())
	response, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return false, err
	}

	answer := strings.ToLower(strings.TrimSpace(response))
	return answer == "y" || answer == "yes", nil
}

func removePathsMissingFromRevision(root, rev string, client revisionFilesProvider, matcher *ignore.Matcher) error {
	targetFiles, err := client.FilesAtRevision(rev)
	if err != nil {
		return err
	}

	currentFiles, err := ignore.WalkIncludedPaths(root, matcher)
	if err != nil {
		return err
	}

	targetSet := make(map[string]struct{}, len(targetFiles))
	for _, file := range targetFiles {
		targetSet[file] = struct{}{}
	}

	toRemove := make([]string, 0)
	for _, file := range currentFiles {
		if _, ok := targetSet[file]; ok {
			continue
		}
		toRemove = append(toRemove, file)
	}

	sort.Sort(sort.Reverse(sort.StringSlice(toRemove)))
	for _, rel := range toRemove {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	return removeEmptyDirs(root, matcher)
}

func removeEmptyDirs(root string, matcher *ignore.Matcher) error {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() || path == root {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if matcher != nil && matcher.Ignored(rel, true) {
			return filepath.SkipDir
		}

		dirs = append(dirs, path)
		return nil
	})
	if err != nil {
		return err
	}

	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, dir := range dirs {
		if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
			continue
		}
	}

	return nil
}

type revisionFilesProvider interface {
	FilesAtRevision(rev string) ([]string, error)
}
