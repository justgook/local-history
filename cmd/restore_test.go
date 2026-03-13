package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	gitclient "github.com/justgook/local-history/internal/git"
	"github.com/justgook/local-history/internal/ignore"
)

func TestRemovePathsMissingFromRevisionRemovesLaterAddedFiles(t *testing.T) {
	root := t.TempDir()
	client := gitclient.New(root, ".history")
	if err := client.InitRepo(); err != nil {
		t.Fatalf("init repo: %v", err)
	}

	keepPath := filepath.Join(root, "keep.txt")
	if err := os.WriteFile(keepPath, []byte("one\n"), 0o644); err != nil {
		t.Fatalf("write keep file: %v", err)
	}
	if err := client.AddAll(); err != nil {
		t.Fatalf("add all: %v", err)
	}
	if err := client.CommitSnapshot(time.Now()); err != nil {
		t.Fatalf("commit snapshot: %v", err)
	}

	laterPath := filepath.Join(root, "later.txt")
	if err := os.WriteFile(laterPath, []byte("two\n"), 0o644); err != nil {
		t.Fatalf("write later file: %v", err)
	}

	if err := client.Restore("HEAD"); err != nil {
		t.Fatalf("restore files from head: %v", err)
	}
	if err := removePathsMissingFromRevision(root, "HEAD", client, ignore.NewDefaultMatcher()); err != nil {
		t.Fatalf("remove paths missing from revision: %v", err)
	}

	if _, err := os.Stat(laterPath); !os.IsNotExist(err) {
		t.Fatalf("expected later-added file to be removed, got err=%v", err)
	}
	if _, err := os.Stat(keepPath); err != nil {
		t.Fatalf("expected keep file to remain: %v", err)
	}
}
