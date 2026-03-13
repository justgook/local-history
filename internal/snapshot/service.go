package snapshot

import (
	"sort"
	"strings"
	"time"

	gitclient "github.com/justgook/local-history/internal/git"
	"github.com/justgook/local-history/internal/ignore"
)

type Result struct {
	Created          bool
	CommitMessage    string
	ChangedFileCount int
	Timestamp        time.Time
}

type Service struct {
	Git    *gitclient.Client
	Ignore *ignore.Matcher
}

func (s *Service) PendingChanges() ([]gitclient.StatusEntry, error) {
	matcher := s.Ignore
	if matcher == nil {
		matcher = ignore.NewDefaultMatcher()
	}

	entries, err := s.Git.StatusEntries()
	if err != nil {
		return nil, err
	}

	return filterIgnoredEntries(entries, matcher), nil
}

func (s *Service) SnapshotNow(now time.Time) (Result, error) {
	entries, err := s.stageAndCollectChanges()
	if err != nil {
		return Result{}, err
	}
	if len(entries) == 0 {
		return Result{Created: false}, nil
	}

	timestamp := now.UTC()
	if err := s.Git.CommitSnapshot(timestamp); err != nil {
		return Result{}, err
	}

	return Result{
		Created:          true,
		CommitMessage:    "snapshot: " + timestamp.Format(time.RFC3339),
		ChangedFileCount: countChangedFiles(entries),
		Timestamp:        timestamp,
	}, nil
}

func (s *Service) Checkpoint(message string) (Result, error) {
	entries, err := s.stageAndCollectChanges()
	if err != nil {
		return Result{}, err
	}
	if len(entries) == 0 {
		return Result{Created: false}, nil
	}

	trimmed := strings.TrimSpace(message)
	if err := s.Git.CommitCheckpoint(trimmed); err != nil {
		return Result{}, err
	}

	return Result{
		Created:          true,
		CommitMessage:    "checkpoint: " + trimmed,
		ChangedFileCount: countChangedFiles(entries),
	}, nil
}

func (s *Service) stageAndCollectChanges() ([]gitclient.StatusEntry, error) {
	matcher := s.Ignore
	if matcher == nil {
		matcher = ignore.NewDefaultMatcher()
	}

	pathspecs, err := snapshotPathspecs(s.Git.RootDir, s.Git, matcher)
	if err != nil {
		return nil, err
	}

	if len(pathspecs) > 0 {
		if err := s.Git.AddPathspecs(pathspecs...); err != nil {
			return nil, err
		}
	}

	entries, err := s.Git.StatusEntries()
	if err != nil {
		return nil, err
	}

	return filterIgnoredEntries(entries, matcher), nil
}

func snapshotPathspecs(root string, client trackedFilesProvider, matcher *ignore.Matcher) ([]string, error) {
	paths, err := ignore.WalkIncludedPaths(root, matcher)
	if err != nil {
		return nil, err
	}

	tracked, err := client.TrackedFiles()
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(paths)+len(tracked))
	combined := make([]string, 0, len(paths)+len(tracked))
	for _, path := range paths {
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		combined = append(combined, path)
	}

	for _, path := range tracked {
		if matcher != nil && matcher.Ignored(path, false) {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		combined = append(combined, path)
	}

	if len(combined) == 0 {
		return nil, nil
	}

	sort.Strings(combined)
	return combined, nil
}

func countChangedFiles(entries []gitclient.StatusEntry) int {
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.Path == "" {
			continue
		}
		seen[entry.Path] = struct{}{}
	}
	return len(seen)
}

func filterIgnoredEntries(entries []gitclient.StatusEntry, matcher *ignore.Matcher) []gitclient.StatusEntry {
	if matcher == nil {
		return entries
	}

	filtered := make([]gitclient.StatusEntry, 0, len(entries))
	for _, entry := range entries {
		path := strings.TrimSuffix(entry.Path, "/")
		if path == "" {
			continue
		}
		if matcher.Ignored(path, strings.HasSuffix(entry.Path, "/")) {
			continue
		}
		entry.Path = path
		filtered = append(filtered, entry)
	}

	return filtered
}

type trackedFilesProvider interface {
	TrackedFiles() ([]string, error)
}
