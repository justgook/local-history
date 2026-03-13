package watcher

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fsnotify/fsnotify"
	"github.com/justgook/local-history/internal/ignore"
)

type Event struct {
	Path string
	Op   string
}

type Watcher struct {
	root    string
	matcher *ignore.Matcher
	fs      *fsnotify.Watcher
	events  chan Event
	errors  chan error

	mu      sync.Mutex
	closed  bool
	watched map[string]struct{}
	once    sync.Once
}

func New(root string, matcher *ignore.Matcher) (*Watcher, error) {
	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}

	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create fsnotify watcher: %w", err)
	}

	w := &Watcher{
		root:    cleanRoot,
		matcher: matcher,
		fs:      fsw,
		events:  make(chan Event, 32),
		errors:  make(chan error, 32),
		watched: make(map[string]struct{}),
	}

	if err := w.addRecursive(cleanRoot); err != nil {
		_ = fsw.Close()
		return nil, err
	}

	go w.run()
	return w, nil
}

func (w *Watcher) Events() <-chan Event {
	return w.events
}

func (w *Watcher) Errors() <-chan error {
	return w.errors
}

func (w *Watcher) Close() error {
	var err error
	w.once.Do(func() {
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()
		err = w.fs.Close()
	})
	return err
}

func (w *Watcher) run() {
	defer close(w.events)
	defer close(w.errors)

	for {
		select {
		case event, ok := <-w.fs.Events:
			if !ok {
				return
			}
			w.handleEvent(event)
		case err, ok := <-w.fs.Errors:
			if !ok {
				return
			}
			w.sendError(err)
		}
	}
}

func (w *Watcher) handleEvent(event fsnotify.Event) {
	rel, err := w.relativePath(event.Name)
	if err != nil {
		w.sendError(fmt.Errorf("make relative path for %q: %w", event.Name, err))
		return
	}

	if rel == "." {
		return
	}

	rel = filepath.Clean(rel)
	info, statErr := os.Lstat(event.Name)
	isDir := statErr == nil && info.IsDir()
	if w.matcher != nil && w.matcher.Ignored(rel, isDir) {
		return
	}

	if event.Has(fsnotify.Create) && isDir {
		if err := w.addRecursive(event.Name); err != nil {
			w.sendError(err)
		}
	}

	if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
		w.removeWatched(event.Name)
	}

	op := normalizeOp(event.Op)
	if op == "" {
		return
	}

	w.sendEvent(Event{Path: filepath.ToSlash(rel), Op: op})
}

func (w *Watcher) addRecursive(root string) error {
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := w.relativePath(path)
		if err != nil {
			return err
		}

		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if rel != "." && w.matcher != nil && w.matcher.Ignored(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if !d.IsDir() {
			return nil
		}

		if err := w.addDir(path); err != nil {
			return err
		}

		return nil
	})
}

func (w *Watcher) addDir(path string) error {
	cleanPath := filepath.Clean(path)

	w.mu.Lock()
	if _, ok := w.watched[cleanPath]; ok {
		w.mu.Unlock()
		return nil
	}
	w.mu.Unlock()

	if err := w.fs.Add(cleanPath); err != nil {
		return fmt.Errorf("watch %q: %w", cleanPath, err)
	}

	w.mu.Lock()
	w.watched[cleanPath] = struct{}{}
	w.mu.Unlock()
	return nil
}

func (w *Watcher) removeWatched(path string) {
	cleanPath := filepath.Clean(path)

	w.mu.Lock()
	defer w.mu.Unlock()
	for watched := range w.watched {
		if watched == cleanPath || strings.HasPrefix(watched, cleanPath+string(filepath.Separator)) {
			delete(w.watched, watched)
		}
	}
}

func (w *Watcher) sendEvent(event Event) {
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if closed {
		return
	}

	select {
	case w.events <- event:
	default:
	}
}

func (w *Watcher) sendError(err error) {
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if closed {
		return
	}

	select {
	case w.errors <- err:
	default:
	}
}

func normalizeOp(op fsnotify.Op) string {
	parts := make([]string, 0, 4)
	if op.Has(fsnotify.Create) {
		parts = append(parts, "create")
	}
	if op.Has(fsnotify.Write) {
		parts = append(parts, "write")
	}
	if op.Has(fsnotify.Remove) {
		parts = append(parts, "remove")
	}
	if op.Has(fsnotify.Rename) {
		parts = append(parts, "rename")
	}
	return strings.Join(parts, "+")
}

func (w *Watcher) relativePath(path string) (string, error) {
	rel, err := filepath.Rel(w.root, path)
	if err != nil {
		return "", err
	}

	clean := filepath.Clean(rel)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes watch root %q", path, w.root)
	}

	return clean, nil
}
