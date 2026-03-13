package watchsession

import (
	"context"
	"sync"
	"time"

	"github.com/justgook/local-history/internal/ignore"
	"github.com/justgook/local-history/internal/snapshot"
	"github.com/justgook/local-history/internal/watcher"
)

type EventType string

const (
	EventWatching        EventType = "watching"
	EventChangeDetected  EventType = "change_detected"
	EventSnapshotStart   EventType = "snapshot_start"
	EventSnapshotCreated EventType = "snapshot_created"
	EventSnapshotSkipped EventType = "snapshot_skipped"
	EventSnapshotFailed  EventType = "snapshot_failed"
	EventWatchError      EventType = "watch_error"
)

type Event struct {
	Type   EventType
	Path   string
	Op     string
	Result snapshot.Result
	Err    error
	When   time.Time
}

type snapshotter interface {
	SnapshotNow(time.Time) (snapshot.Result, error)
}

type changeSource interface {
	Events() <-chan watcher.Event
	Errors() <-chan error
	Close() error
}

type Session struct {
	source   changeSource
	snapshot snapshotter
	now      func() time.Time
	debounce time.Duration

	events chan Event
	close  sync.Once
	mu     sync.Mutex
	closed bool

	runMu   sync.Mutex
	stateMu sync.Mutex
	pending bool

	timerMu sync.Mutex
	timer   *time.Timer
}

func New(source changeSource, snapshotter snapshotter, debounce time.Duration) *Session {
	return &Session{
		source:   source,
		snapshot: snapshotter,
		debounce: debounce,
		now:      time.Now,
		events:   make(chan Event, 32),
	}
}

func NewWatcherSession(root string, matcher *ignore.Matcher, snapshotter snapshotter, debounce time.Duration) (*Session, error) {
	source, err := watcher.New(root, matcher)
	if err != nil {
		return nil, err
	}
	return New(source, snapshotter, debounce), nil
}

func (s *Session) Events() <-chan Event {
	return s.events
}

func (s *Session) Close() error {
	var err error
	s.close.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()

		s.stopTimer()
		err = s.source.Close()
	})
	return err
}

func (s *Session) Run(ctx context.Context) error {
	defer close(s.events)
	defer s.Close()

	s.send(Event{Type: EventWatching, When: s.now()})

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-s.source.Events():
			if !ok {
				return nil
			}
			s.handleSourceEvent(event)
		case err, ok := <-s.source.Errors():
			if !ok {
				return nil
			}
			s.send(Event{Type: EventWatchError, Err: err, When: s.now()})
			return err
		}
	}
}

func (s *Session) handleSourceEvent(event watcher.Event) {
	s.stateMu.Lock()
	if !s.pending {
		s.pending = true
		s.send(Event{Type: EventChangeDetected, Path: event.Path, Op: event.Op, When: s.now()})
	}
	s.stateMu.Unlock()

	s.resetTimer()
}

func (s *Session) resetTimer() {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()

	if s.isClosed() {
		return
	}

	if s.timer == nil {
		s.timer = time.AfterFunc(s.debounce, s.runSnapshot)
		return
	}

	s.timer.Reset(s.debounce)
}

func (s *Session) stopTimer() {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()

	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

func (s *Session) runSnapshot() {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	if s.isClosed() {
		return
	}

	s.timerMu.Lock()
	s.timer = nil
	s.timerMu.Unlock()

	s.stateMu.Lock()
	s.pending = false
	s.stateMu.Unlock()

	when := s.now()
	s.send(Event{Type: EventSnapshotStart, When: when})

	result, err := s.snapshot.SnapshotNow(when)
	if err != nil {
		s.send(Event{Type: EventSnapshotFailed, Err: err, When: s.now()})
		return
	}

	eventType := EventSnapshotSkipped
	if result.Created {
		eventType = EventSnapshotCreated
	}

	s.send(Event{Type: eventType, Result: result, When: s.now()})
}

func (s *Session) send(event Event) {
	if s.isClosed() {
		return
	}

	select {
	case s.events <- event:
	default:
	}
}

func (s *Session) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}
