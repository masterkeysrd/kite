package engine

import (
	"sync"
	"time"
)

// Clock is an injectable time source used by the engine for frame scheduling.
// The real implementation delegates to the standard library; tests supply a
// fake implementation to exercise time-dependent behaviour deterministically.
//
// Clock implementations must be safe for concurrent use.
type Clock interface {
	// Now returns the current time.
	Now() time.Time

	// After returns a channel that receives the current time after duration d
	// has elapsed. The channel is never closed.
	After(d time.Duration) <-chan time.Time
}

// realClock is the default Clock backed by the standard library.
type realClock struct{}

// RealClock returns a Clock that delegates to time.Now and time.After.
func RealClock() Clock { return realClock{} }

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// Timer represents a scheduled timeout or interval.
type Timer struct {
	stop func()
}

// Stop cancels the timer.
func (t *Timer) Stop() {
	if t.stop != nil {
		t.stop()
	}
}

// SetTimeout schedules fn to run on the main thread after the specified delay.
// It is safe to call from any goroutine.
func (s *Scheduler) SetTimeout(fn func(), delay time.Duration) *Timer {
	var stopOnce sync.Once
	t := time.AfterFunc(delay, func() {
		s.QueueMacrotask(fn)
	})
	return &Timer{
		stop: func() {
			stopOnce.Do(func() {
				t.Stop()
			})
		},
	}
}

// SetInterval schedules fn to run on the main thread repeatedly at the specified interval.
// It is safe to call from any goroutine.
func (s *Scheduler) SetInterval(fn func(), interval time.Duration) *Timer {
	var stopOnce sync.Once
	ticker := time.NewTicker(interval)
	done := make(chan struct{})
	tick := func() {
		select {
		case <-done:
			return
		default:
			fn()
		}
	}

	go func() {
		for {
			select {
			case <-ticker.C:
				s.QueueMacrotask(tick)
			case <-done:
				return
			}
		}
	}()

	return &Timer{
		stop: func() {
			stopOnce.Do(func() {
				ticker.Stop()
				close(done)
			})
		},
	}
}
