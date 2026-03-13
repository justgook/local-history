package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRestoreFileHandlesNestedSlashPath(t *testing.T) {
	client, root := newTestClient(t)

	nested := filepath.Join(root, "dir", "child.txt")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatalf("mkdir nested dir: %v", err)
	}
	writeGitTestFile(t, nested, "one\n")
	if err := client.AddAll(); err != nil {
		t.Fatalf("add all: %v", err)
	}
	if err := client.CommitSnapshot(time.Now()); err != nil {
		t.Fatalf("commit snapshot: %v", err)
	}

	writeGitTestFile(t, nested, "two\n")
	if err := client.RestoreFile("HEAD", "dir/child.txt"); err != nil {
		t.Fatalf("restore nested file: %v", err)
	}

	contents, err := os.ReadFile(nested)
	if err != nil {
		t.Fatalf("read restored file: %v", err)
	}
	if string(contents) != "one\n" {
		t.Fatalf("expected restored contents, got %q", string(contents))
	}
}

func TestRestoreFileRejectsOutsideRepoPath(t *testing.T) {
	client, _ := newTestClient(t)

	err := client.RestoreFile("HEAD", "../outside.txt")
	if err == nil {
		t.Fatal("expected restore file to reject outside path")
	}
}

func TestShowPatchReturnsFileDiff(t *testing.T) {
	client, root := newTestClient(t)

	file := filepath.Join(root, "note.txt")
	writeGitTestFile(t, file, "one\n")
	if err := client.AddAll(); err != nil {
		t.Fatalf("add all: %v", err)
	}
	if err := client.CommitSnapshot(time.Now()); err != nil {
		t.Fatalf("commit snapshot: %v", err)
	}

	writeGitTestFile(t, file, "one\ntwo\n")
	if err := client.AddAll(); err != nil {
		t.Fatalf("add all second: %v", err)
	}
	if err := client.CommitSnapshot(time.Now()); err != nil {
		t.Fatalf("commit second snapshot: %v", err)
	}

	patch, err := client.ShowPatch("HEAD", "note.txt")
	if err != nil {
		t.Fatalf("show patch: %v", err)
	}
	if patch == "" {
		t.Fatal("expected patch output")
	}
	if !strings.Contains(patch, "diff --git a/note.txt b/note.txt") {
		t.Fatalf("expected diff header, got %q", patch)
	}
	if !strings.Contains(patch, "+two") {
		t.Fatalf("expected added line in patch, got %q", patch)
	}
}

func TestShowPatchRejectsOutsideRepoPath(t *testing.T) {
	client, _ := newTestClient(t)

	_, err := client.ShowPatch("HEAD", "../outside.txt")
	if err == nil {
		t.Fatal("expected show patch to reject outside path")
	}
}

func newTestClient(t *testing.T) (*Client, string) {
	t.Helper()

	root := t.TempDir()
	client := New(root, ".history")
	if err := client.InitRepo(); err != nil {
		t.Fatalf("init repo: %v", err)
	}
	return client, root
}

func writeGitTestFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file %s: %v", path, err)
	}
}
