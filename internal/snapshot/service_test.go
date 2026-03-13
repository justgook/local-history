package snapshot

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gitclient "github.com/justgook/local-history/internal/git"
	"github.com/justgook/local-history/internal/ignore"
)

func TestSnapshotNowSkipsEmptyCommit(t *testing.T) {
	service, _ := newTestService(t)

	result, err := service.SnapshotNow(time.Now())
	if err != nil {
		t.Fatalf("snapshot now: %v", err)
	}
	if result.Created {
		t.Fatal("expected empty snapshot to be skipped")
	}

	pending, err := service.PendingChanges()
	if err != nil {
		t.Fatalf("pending changes: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("expected no pending project changes, got %+v", pending)
	}
}

func TestSnapshotNowCapturesRename(t *testing.T) {
	service, root := newTestService(t)

	writeFile(t, filepath.Join(root, "old.txt"), "one\n")
	first := serviceMustSnapshot(t, service)
	if !first.Created {
		t.Fatal("expected initial snapshot to be created")
	}

	if err := os.Rename(filepath.Join(root, "old.txt"), filepath.Join(root, "new.txt")); err != nil {
		t.Fatalf("rename file: %v", err)
	}

	second := serviceMustSnapshot(t, service)
	if !second.Created {
		t.Fatal("expected rename snapshot to be created")
	}

	nameStatus := gitOutput(t, root, "diff-tree", "--no-commit-id", "--name-status", "--find-renames", "-r", "HEAD")
	if !strings.Contains(nameStatus, "old.txt") || !strings.Contains(nameStatus, "new.txt") {
		t.Fatalf("expected rename diff to mention old and new paths, got %q", nameStatus)
	}
}

func TestSnapshotNowCapturesDelete(t *testing.T) {
	service, root := newTestService(t)

	writeFile(t, filepath.Join(root, "gone.txt"), "one\n")
	created := serviceMustSnapshot(t, service)
	if !created.Created {
		t.Fatal("expected initial snapshot to be created")
	}

	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatalf("remove file: %v", err)
	}

	deleted := serviceMustSnapshot(t, service)
	if !deleted.Created {
		t.Fatal("expected delete snapshot to be created")
	}

	tree := gitOutput(t, root, "ls-tree", "--name-only", "HEAD")
	if strings.Contains(tree, "gone.txt") {
		t.Fatalf("expected deleted file to be absent from latest tree, got %q", tree)
	}

	nameStatus := gitOutput(t, root, "diff-tree", "--no-commit-id", "--name-status", "-r", "HEAD")
	if !strings.Contains(nameStatus, "D	gone.txt") {
		t.Fatalf("expected delete diff to mention gone.txt, got %q", nameStatus)
	}
}

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()

	root := t.TempDir()
	client := gitclient.New(root, ".history")
	if err := client.InitRepo(); err != nil {
		t.Fatalf("init repo: %v", err)
	}

	return &Service{Git: client, Ignore: ignore.NewDefaultMatcher()}, root
}

func serviceMustSnapshot(t *testing.T, service *Service) Result {
	t.Helper()

	result, err := service.SnapshotNow(time.Now())
	if err != nil {
		t.Fatalf("snapshot now: %v", err)
	}
	return result
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file %s: %v", path, err)
	}
}

func gitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()

	gitArgs := append([]string{"--git-dir=.history", "--work-tree=."}, args...)
	cmd := exec.Command("git", gitArgs...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}
