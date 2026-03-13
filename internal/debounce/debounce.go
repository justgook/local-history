package debounce

import (
	"sync"
	"time"
)

type Debouncer struct {
	duration time.Duration
	fn       func()

	mu      sync.Mutex
	timer   *time.Timer
	dirty   bool
	stopped bool
}

func New(duration time.Duration, fn func()) *Debouncer {
	if fn == nil {
		fn = func() {}
	}

	return &Debouncer{
		duration: duration,
		fn:       fn,
	}
}

func (d *Debouncer) Trigger() {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.stopped {
		return
	}

	d.dirty = true
	if d.timer == nil {
		d.timer = time.AfterFunc(d.duration, d.fire)
		return
	}

	d.timer.Reset(d.duration)
}

func (d *Debouncer) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.stopped = true
	d.dirty = false
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

func (d *Debouncer) fire() {
	d.mu.Lock()
	if d.stopped || !d.dirty {
		d.mu.Unlock()
		return
	}

	d.dirty = false
	d.timer = nil
	fn := d.fn
	d.mu.Unlock()

	fn()
}
