package engine

import (
	"time"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// ScheduleTimeout schedules a top-level notification on the host clock.
// The live loop shares its wake timer with rendering; stepped hosts sample
// the same deadlines at frame entry without starting a timer goroutine.
func (l *Loop[R]) ScheduleTimeout(d time.Duration, fn func()) {
	l.timeouts.Add(l.Clock.Now().Add(max(0, d)), fn)
	l.Wake()
}

// ClearTimeouts drops pending callbacks and invalidates queued tasks when
// a retained host closes, before another session can use the same scheduler.
func (l *Loop[R]) ClearTimeouts() {
	l.timeouts = internaldom.Timeouts{}
	l.timeoutSession++
}

// TimeoutDue reports whether a manually stepped loop has a ready deadline.
func (l *Loop[R]) TimeoutDue() bool {
	next, ok := l.timeouts.Next()

	return ok && !next.After(l.Clock.Now())
}

func (l *Loop[R]) queueTimeouts() {
	if _, ok := l.timeouts.Next(); ok {
		l.timeouts.Drain(l.Clock.Now(), l.enqueueTimeout)
	}
}

func (l *Loop[R]) enqueueTimeout(fn func()) {
	session := l.timeoutSession
	l.Scheduler.QueueMacrotask(func() {
		if session != l.timeoutSession {
			return
		}
		outer := l.depth
		l.depth = 0
		defer func() { l.depth = outer }()
		fn()
	})
}

func (l *Loop[R]) wakeDelay(delay time.Duration) time.Duration {
	if next, ok := l.timeouts.Next(); ok {
		until := max(time.Nanosecond, next.Sub(l.Clock.Now()))
		if delay <= 0 || until < delay {
			return until
		}
	}

	return delay
}
