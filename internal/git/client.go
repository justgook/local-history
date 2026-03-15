package git

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAuthorName  = "local-history"
	defaultAuthorEmail = "local-history@localhost"
)

type Commit struct {
	Hash      string
	Timestamp time.Time
	Message   string
}

type StatusEntry struct {
	Code string
	Path string
}

type SnapshotDetails struct {
	Hash           string
	Timestamp      time.Time
	Message        string
	ChangedFiles   []string
	ChangedEntries []ChangedEntry
	StatSummary    string
}

type ChangedEntry struct {
	Path   string
	Status string
}

type Client struct {
	RootDir    string
	HistoryDir string
}

func New(rootDir, historyDir string) *Client {
	return &Client{RootDir: rootDir, HistoryDir: historyDir}
}

func (c *Client) InitRepo() error {
	if err := os.MkdirAll(c.gitDirPath(), 0o755); err != nil {
		return fmt.Errorf("create history dir: %w", err)
	}

	if _, err := c.run("init"); err != nil {
		return err
	}

	return nil
}

func (c *Client) AddAll() error {
	return c.AddPathspecs(".")
}

func (c *Client) AddPathspecs(pathspecs ...string) error {
	if len(pathspecs) == 0 {
		return nil
	}

	input := strings.Join(pathspecs, "\x00") + "\x00"
	_, err := c.runWithInput(strings.NewReader(input), nil, "add", "-f", "-A", "--pathspec-from-file=-", "--pathspec-file-nul")
	return err
}

func (c *Client) TrackedFiles() ([]string, error) {
	out, err := c.run("ls-files", "-z")
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimRight(out, "\x00")
	if trimmed == "" {
		return nil, nil
	}

	files := strings.Split(trimmed, "\x00")
	sort.Strings(files)
	return files, nil
}

func (c *Client) HasChanges() (bool, error) {
	entries, err := c.StatusEntries()
	if err != nil {
		return false, err
	}

	return len(entries) > 0, nil
}

func (c *Client) StatusEntries() ([]StatusEntry, error) {
	out, err := c.run("status", "--porcelain")
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return nil, nil
	}

	lines := strings.Split(trimmed, "\n")
	entries := make([]StatusEntry, 0, len(lines))
	for _, line := range lines {
		if len(line) < 4 {
			continue
		}

		entries = append(entries, StatusEntry{
			Code: strings.TrimSpace(line[:2]),
			Path: strings.TrimSpace(line[3:]),
		})
	}

	return entries, nil
}

func (c *Client) CommitSnapshot(t time.Time) error {
	message := fmt.Sprintf("snapshot: %s", t.UTC().Format(time.RFC3339))
	return c.commit(message)
}

func (c *Client) CommitCheckpoint(message string) error {
	return c.commit(fmt.Sprintf("checkpoint: %s", strings.TrimSpace(message)))
}

func (c *Client) Log() ([]Commit, error) {
	out, err := c.run("log", "--format=%H%x1f%cI%x1f%s")
	if err != nil {
		if isMissingHead(err) {
			return nil, nil
		}
		return nil, err
	}

	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return nil, nil
	}

	lines := strings.Split(trimmed, "\n")
	commits := make([]Commit, 0, len(lines))
	for _, line := range lines {
		parts := strings.Split(line, "\x1f")
		if len(parts) != 3 {
			continue
		}

		timestamp, err := time.Parse(time.RFC3339, parts[1])
		if err != nil {
			return nil, fmt.Errorf("parse commit time: %w", err)
		}

		commits = append(commits, Commit{Hash: parts[0], Timestamp: timestamp, Message: parts[2]})
	}

	return commits, nil
}

func (c *Client) Show(rev string) (SnapshotDetails, error) {
	out, err := c.run("show", "--stat", "--format=%H%x1f%cI%x1f%s%x1f", rev)
	if err != nil {
		return SnapshotDetails{}, err
	}

	parts := strings.SplitN(out, "\x1f", 4)
	if len(parts) != 4 {
		return SnapshotDetails{}, errors.New("unexpected git show output")
	}

	timestamp, err := time.Parse(time.RFC3339, strings.TrimSpace(parts[1]))
	if err != nil {
		return SnapshotDetails{}, fmt.Errorf("parse snapshot time: %w", err)
	}

	body := strings.TrimSpace(parts[3])
	lines := strings.Split(body, "\n")
	statSummary := ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.Contains(line, "file changed") || strings.Contains(line, "files changed") {
			statSummary = line
		}
	}

	nameStatusOut, err := c.run("diff-tree", "--no-commit-id", "--name-status", "-r", rev)
	if err != nil {
		return SnapshotDetails{}, err
	}
	entries := parseChangedEntries(nameStatusOut)
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		files = append(files, entry.Path)
	}

	return SnapshotDetails{
		Hash:           strings.TrimSpace(parts[0]),
		Timestamp:      timestamp,
		Message:        strings.TrimSpace(parts[2]),
		ChangedFiles:   files,
		ChangedEntries: entries,
		StatSummary:    statSummary,
	}, nil
}

func parseChangedEntries(out string) []ChangedEntry {
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return nil
	}

	lines := strings.Split(trimmed, "\n")
	entries := make([]ChangedEntry, 0, len(lines))
	for _, line := range lines {
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}

		status := strings.TrimSpace(fields[0])
		path := strings.TrimSpace(fields[len(fields)-1])
		if status == "" || path == "" || !isNameStatusCode(status) {
			continue
		}
		entries = append(entries, ChangedEntry{Path: path, Status: status})
	}
	return entries
}

func isNameStatusCode(status string) bool {
	for i, r := range status {
		if i == 0 {
			if r < 'A' || r > 'Z' {
				return false
			}
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (c *Client) Diff(a, b *string) (string, error) {
	args := []string{"diff"}
	if a != nil {
		args = append(args, *a)
	}
	if b != nil {
		args = append(args, *b)
	}
	return c.run(args...)
}

func (c *Client) ShowPatch(rev, filePath string) (string, error) {
	cleanPath, err := normalizeRepoPath(filePath)
	if err != nil {
		return "", err
	}

	out, err := c.run("show", "--format=", rev, "--", cleanPath)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(out, "\n"), nil
}

func (c *Client) ConvertSnapshotToCheckpoint(rev, message string) error {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return errors.New("checkpoint message must not be empty")
	}

	newMessage := "checkpoint: " + trimmed
	script := fmt.Sprintf(`if [ "$GIT_COMMIT" = %s ]; then printf %%s %s; else cat; fi`, strconv.Quote(rev), strconv.Quote(newMessage))
	_, err := c.runGitDirOnlyWithEnv([]string{
		"FILTER_BRANCH_SQUELCH_WARNING=1",
	}, "filter-branch", "-f", "--env-filter", `export GIT_COMMITTER_DATE="$GIT_AUTHOR_DATE"`, "--msg-filter", script, "--", "--all")
	if err != nil {
		return err
	}

	refs, err := c.runGitDirOnly("for-each-ref", "--format=%(refname)", "refs/original/")
	if err == nil {
		for _, ref := range strings.Split(strings.TrimSpace(refs), "\n") {
			ref = strings.TrimSpace(ref)
			if ref == "" {
				continue
			}
			_, _ = c.runGitDirOnly("update-ref", "-d", ref)
		}
	}
	return nil
}

func (c *Client) Restore(rev string) error {
	_, err := c.run("restore", "--source", rev, ".")
	return err
}

func (c *Client) RestoreFile(rev, path string) error {
	cleanPath, err := normalizeRepoPath(path)
	if err != nil {
		return err
	}

	_, err = c.run("restore", "--source", rev, "--", cleanPath)
	return err
}

func (c *Client) FilesAtRevision(rev string) ([]string, error) {
	out, err := c.run("ls-tree", "-r", "--name-only", "-z", rev)
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimRight(out, "\x00")
	if trimmed == "" {
		return nil, nil
	}

	files := strings.Split(trimmed, "\x00")
	sort.Strings(files)
	return files, nil
}

func (c *Client) commit(message string) error {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return errors.New("commit message must not be empty")
	}

	_, err := c.runWithEnv([]string{
		"GIT_AUTHOR_NAME=" + defaultAuthorName,
		"GIT_AUTHOR_EMAIL=" + defaultAuthorEmail,
		"GIT_COMMITTER_NAME=" + defaultAuthorName,
		"GIT_COMMITTER_EMAIL=" + defaultAuthorEmail,
	}, "commit", "-m", trimmed)
	return err
}

func (c *Client) run(args ...string) (string, error) {
	return c.runWithInput(nil, nil, args...)
}

func (c *Client) runGitDirOnly(args ...string) (string, error) {
	return c.runGitDirOnlyWithInput(nil, nil, args...)
}

func (c *Client) runWithEnv(extraEnv []string, args ...string) (string, error) {
	return c.runWithInput(nil, extraEnv, args...)
}

func (c *Client) runGitDirOnlyWithEnv(extraEnv []string, args ...string) (string, error) {
	return c.runGitDirOnlyWithInput(nil, extraEnv, args...)
}

func (c *Client) runWithInput(stdin io.Reader, extraEnv []string, args ...string) (string, error) {
	if c.RootDir == "" {
		return "", errors.New("git root directory is required")
	}
	if c.HistoryDir == "" {
		return "", errors.New("history directory is required")
	}

	gitArgs := append([]string{"--git-dir=" + c.HistoryDir, "--work-tree=."}, args...)
	cmd := exec.Command("git", gitArgs...)
	cmd.Dir = c.RootDir
	cmd.Env = append(os.Environ(), extraEnv...)
	cmd.Stdin = stdin

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}

	return stdout.String(), nil
}

func (c *Client) runGitDirOnlyWithInput(stdin io.Reader, extraEnv []string, args ...string) (string, error) {
	if c.RootDir == "" {
		return "", errors.New("git root directory is required")
	}
	if c.HistoryDir == "" {
		return "", errors.New("history directory is required")
	}

	gitArgs := append([]string{"--git-dir=" + c.HistoryDir}, args...)
	cmd := exec.Command("git", gitArgs...)
	cmd.Dir = c.RootDir
	cmd.Env = append(os.Environ(), extraEnv...)
	cmd.Stdin = stdin

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}

	return stdout.String(), nil
}

func (c *Client) gitDirPath() string {
	if filepath.IsAbs(c.HistoryDir) {
		return c.HistoryDir
	}
	return filepath.Join(c.RootDir, c.HistoryDir)
}

func isMissingHead(err error) bool {
	return strings.Contains(err.Error(), "does not have any commits yet") || strings.Contains(err.Error(), "unknown revision or path not in the working tree") || strings.Contains(err.Error(), "your current branch 'master' does not have any commits yet")
}

func normalizeRepoPath(input string) (string, error) {
	replaced := strings.ReplaceAll(strings.TrimSpace(input), "\\", "/")
	clean := path.Clean(replaced)

	switch {
	case clean == "." || clean == "":
		return "", errors.New("restore file path must not be current directory")
	case strings.HasPrefix(clean, "../") || clean == "..":
		return "", errors.New("restore file path must stay inside the project")
	case path.IsAbs(clean):
		return "", errors.New("restore file path must be relative")
	default:
		return clean, nil
	}
}
