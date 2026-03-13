package debounce

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestDebouncerCollapsesRapidTriggers(t *testing.T) {
	var calls atomic.Int32
	fired := make(chan struct{}, 2)

	d := New(50*time.Millisecond, func() {
		calls.Add(1)
		fired <- struct{}{}
	})
	defer d.Stop()

	d.Trigger()
	time.Sleep(20 * time.Millisecond)
	d.Trigger()
	time.Sleep(20 * time.Millisecond)
	d.Trigger()

	select {
	case <-fired:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("timed out waiting for debounced callback")
	}

	time.Sleep(80 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 callback, got %d", got)
	}
}

func TestDebouncerFiresAgainAfterQuietPeriod(t *testing.T) {
	var calls atomic.Int32
	fired := make(chan struct{}, 4)

	d := New(40*time.Millisecond, func() {
		calls.Add(1)
		fired <- struct{}{}
	})
	defer d.Stop()

	d.Trigger()
	waitForFire(t, fired)

	d.Trigger()
	waitForFire(t, fired)

	if got := calls.Load(); got != 2 {
		t.Fatalf("expected 2 callbacks, got %d", got)
	}
}

func TestDebouncerStopPreventsPendingCallback(t *testing.T) {
	var calls atomic.Int32

	d := New(80*time.Millisecond, func() {
		calls.Add(1)
	})

	d.Trigger()
	d.Stop()
	time.Sleep(120 * time.Millisecond)

	if got := calls.Load(); got != 0 {
		t.Fatalf("expected no callbacks after stop, got %d", got)
	}
}

func waitForFire(t *testing.T, fired <-chan struct{}) {
	t.Helper()

	select {
	case <-fired:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("timed out waiting for debounced callback")
	}
}
