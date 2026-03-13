package watcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/justgook/local-history/internal/ignore"
)

func TestWatcherEmitsEventForFileEdit(t *testing.T) {
	root := t.TempDir()
	watcher, err := New(root, ignore.NewDefaultMatcher())
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer watcher.Close()

	file := filepath.Join(root, "a.txt")
	if err := os.WriteFile(file, []byte("one\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	event := waitForEvent(t, watcher.Events())
	if event.Path != "a.txt" {
		t.Fatalf("expected a.txt event, got %q", event.Path)
	}
}

func TestWatcherIgnoresExcludedDirectories(t *testing.T) {
	root := t.TempDir()
	watcher, err := New(root, ignore.NewDefaultMatcher())
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer watcher.Close()

	ignoredDir := filepath.Join(root, "build")
	if err := os.MkdirAll(ignoredDir, 0o755); err != nil {
		t.Fatalf("mkdir ignored dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ignoredDir, "artifact.txt"), []byte("ignored\n"), 0o644); err != nil {
		t.Fatalf("write ignored file: %v", err)
	}

	ensureNoEvent(t, watcher.Events(), 300*time.Millisecond)
}

func TestWatcherAddsNewDirectories(t *testing.T) {
	root := t.TempDir()
	watcher, err := New(root, ignore.NewDefaultMatcher())
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer watcher.Close()

	newDir := filepath.Join(root, "nested")
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	_ = waitForEvent(t, watcher.Events())

	file := filepath.Join(newDir, "file.txt")
	if err := os.WriteFile(file, []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write nested file: %v", err)
	}

	event := waitForEvent(t, watcher.Events())
	if event.Path != "nested/file.txt" {
		t.Fatalf("expected nested/file.txt event, got %q", event.Path)
	}
}

func TestWatcherHandlesTempFileRenamePattern(t *testing.T) {
	root := t.TempDir()
	watcher, err := New(root, ignore.NewDefaultMatcher())
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer watcher.Close()

	target := filepath.Join(root, "a.txt")
	if err := os.WriteFile(target, []byte("one\n"), 0o644); err != nil {
		t.Fatalf("write target file: %v", err)
	}
	_ = waitForEvent(t, watcher.Events())

	temp := filepath.Join(root, "a.txt.tmp")
	if err := os.WriteFile(temp, []byte("two\n"), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	if err := os.Rename(temp, target); err != nil {
		t.Fatalf("rename temp over target: %v", err)
	}

	events := collectEvents(t, watcher.Events(), 600*time.Millisecond)
	if len(events) == 0 {
		t.Fatal("expected at least one watcher event for temp-file rename pattern")
	}

	seenTarget := false
	for _, event := range events {
		if event.Path == "a.txt" {
			seenTarget = true
			break
		}
	}
	if !seenTarget {
		t.Fatalf("expected an event for a.txt, got %+v", events)
	}
}

func TestWatcherSkipsSymlinkedDirectories(t *testing.T) {
	root := t.TempDir()
	external := t.TempDir()
	linkedDir := filepath.Join(root, "linked")
	if err := os.Symlink(external, linkedDir); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	watcher, err := New(root, ignore.NewDefaultMatcher())
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer watcher.Close()

	if err := os.WriteFile(filepath.Join(external, "outside.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write external file: %v", err)
	}

	events := collectEvents(t, watcher.Events(), 300*time.Millisecond)
	for _, event := range events {
		if event.Path == "linked/outside.txt" {
			t.Fatalf("unexpected nested symlink event: %+v", event)
		}
	}
}

func waitForEvent(t *testing.T, events <-chan Event) Event {
	t.Helper()

	select {
	case event, ok := <-events:
		if !ok {
			t.Fatal("events channel closed")
		}
		return event
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for watcher event")
		return Event{}
	}
}

func ensureNoEvent(t *testing.T, events <-chan Event, timeout time.Duration) {
	t.Helper()

	select {
	case event := <-events:
		t.Fatalf("unexpected watcher event: %+v", event)
	case <-time.After(timeout):
	}
}

func collectEvents(t *testing.T, events <-chan Event, timeout time.Duration) []Event {
	t.Helper()

	collected := make([]Event, 0)
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case event, ok := <-events:
			if !ok {
				return collected
			}
			collected = append(collected, event)
		case <-timer.C:
			return collected
		}
	}
}
