package watchsession

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/justgook/local-history/internal/snapshot"
	"github.com/justgook/local-history/internal/watcher"
)

func TestSessionCollapsesBurstIntoSingleSnapshot(t *testing.T) {
	source := newFakeSource()
	snapshotter := &fakeSnapshotter{
		results: []snapshot.Result{{Created: true, ChangedFileCount: 2}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	session := New(source, snapshotter, 30*time.Millisecond)
	go func() {
		_ = session.Run(ctx)
	}()

	assertEventType(t, session.Events(), EventWatching)

	source.events <- watcher.Event{Path: "a.txt", Op: "write"}
	source.events <- watcher.Event{Path: "a.txt", Op: "write"}

	assertEventType(t, session.Events(), EventChangeDetected)
	assertEventType(t, session.Events(), EventSnapshotStart)
	event := waitForEvent(t, session.Events())
	if event.Type != EventSnapshotCreated {
		t.Fatalf("expected snapshot created event, got %s", event.Type)
	}
	if event.Result.ChangedFileCount != 2 {
		t.Fatalf("expected 2 changed files, got %d", event.Result.ChangedFileCount)
	}

	if calls := snapshotter.CallCount(); calls != 1 {
		t.Fatalf("expected 1 snapshot call, got %d", calls)
	}

	cancel()
}

func TestSessionContinuesAfterSnapshotFailure(t *testing.T) {
	source := newFakeSource()
	snapshotter := &fakeSnapshotter{
		errs:    []error{errors.New("boom")},
		results: []snapshot.Result{{Created: false}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	session := New(source, snapshotter, 20*time.Millisecond)
	go func() {
		_ = session.Run(ctx)
	}()

	assertEventType(t, session.Events(), EventWatching)

	source.events <- watcher.Event{Path: "a.txt", Op: "write"}
	assertEventType(t, session.Events(), EventChangeDetected)
	assertEventType(t, session.Events(), EventSnapshotStart)
	assertEventType(t, session.Events(), EventSnapshotFailed)

	source.events <- watcher.Event{Path: "b.txt", Op: "write"}
	assertEventType(t, session.Events(), EventChangeDetected)
	assertEventType(t, session.Events(), EventSnapshotStart)
	assertEventType(t, session.Events(), EventSnapshotSkipped)

	if calls := snapshotter.CallCount(); calls != 2 {
		t.Fatalf("expected 2 snapshot calls, got %d", calls)
	}
}

func TestSessionReturnsWatcherError(t *testing.T) {
	source := newFakeSource()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	session := New(source, &fakeSnapshotter{}, 20*time.Millisecond)
	runErr := make(chan error, 1)
	go func() {
		runErr <- session.Run(ctx)
	}()

	assertEventType(t, session.Events(), EventWatching)

	want := errors.New("watch failed")
	source.errors <- want

	event := waitForEvent(t, session.Events())
	if event.Type != EventWatchError {
		t.Fatalf("expected watch error event, got %s", event.Type)
	}
	if !errors.Is(event.Err, want) {
		t.Fatalf("expected watch error %v, got %v", want, event.Err)
	}

	select {
	case err := <-runErr:
		if !errors.Is(err, want) {
			t.Fatalf("expected run error %v, got %v", want, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for session error")
	}
}

type fakeSource struct {
	events chan watcher.Event
	errors chan error
	close  sync.Once
	closed chan struct{}
}

func newFakeSource() *fakeSource {
	return &fakeSource{
		events: make(chan watcher.Event, 8),
		errors: make(chan error, 8),
		closed: make(chan struct{}),
	}
}

func (f *fakeSource) Events() <-chan watcher.Event {
	return f.events
}

func (f *fakeSource) Errors() <-chan error {
	return f.errors
}

func (f *fakeSource) Close() error {
	f.close.Do(func() {
		close(f.closed)
		close(f.events)
		close(f.errors)
	})
	return nil
}

type fakeSnapshotter struct {
	mu      sync.Mutex
	results []snapshot.Result
	errs    []error
	calls   int
}

func (f *fakeSnapshotter) SnapshotNow(time.Time) (snapshot.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	call := f.calls
	f.calls++
	if call < len(f.errs) && f.errs[call] != nil {
		return snapshot.Result{}, f.errs[call]
	}
	if call < len(f.results) {
		return f.results[call], nil
	}
	return snapshot.Result{}, nil
}

func (f *fakeSnapshotter) CallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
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
		t.Fatal("timed out waiting for session event")
		return Event{}
	}
}

func assertEventType(t *testing.T, events <-chan Event, want EventType) {
	t.Helper()

	event := waitForEvent(t, events)
	if event.Type != want {
		t.Fatalf("expected event %s, got %s", want, event.Type)
	}
}
