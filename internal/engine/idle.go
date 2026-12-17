package engine

import (
	"sync"
	"sync/atomic"
)

type activitySlot = atomic.Pointer[Activity]

// Activity passively reports loop transitions to a test harness. Without an
// observer, scheduling is unchanged and no idle checks run.
type Activity struct {
	mu      sync.Mutex
	version uint64
	busy    func()
	idle    func()
}

// NewActivity binds optional notifications before the loop starts. Busy runs
// on any posting goroutine and idle on the loop goroutine. Neither callback
// may wait for loop work or call back into the activity.
func NewActivity(busy, idle func()) *Activity {
	return &Activity{busy: busy, idle: idle}
}

// Busy announces a wakeup from any goroutine.
func (a *Activity) Busy() {
	if a != nil {
		a.mu.Lock()
		a.version++
		if a.busy != nil {
			a.busy()
		}
		a.mu.Unlock()
	}
}

// Rest publishes idle from the owning loop unless a wake overlapped the check.
func (a *Activity) Rest(idle func() bool) {
	if a == nil || a.idle == nil || idle == nil {
		return
	}
	a.mu.Lock()
	version := a.version
	a.mu.Unlock()
	if !idle() {
		return
	}
	a.mu.Lock()
	if version == a.version {
		a.idle()
	}
	a.mu.Unlock()
}

// ObserveActivity installs a passive loop observer before the session starts.
func (in *Inbox[R]) ObserveActivity(a *Activity) { in.activity.Store(a) }

func (l *Loop[R]) observe() *Activity {
	if l.Inbox == nil {
		return nil
	}
	return l.activity.Load()
}

// FrameClean reports whether the current manually stepped frame has no more
// document changes. Only the owner may call it between frame opportunities.
func (l *Loop[R]) FrameClean() bool {
	if l.Scheduler.HasPendingTasks() {
		return false
	}
	if l.Inbox != nil {
		tasks, samples := l.pending()
		if tasks || samples {
			return false
		}
	}
	if l.Visible != nil && !l.Visible() {
		return true
	}
	return !l.Runner.NeedsFrame() && len(l.scroll) == 0
}

// Idle reports whether no immediate work or requested frame remains. Only
// the owning goroutine may call it. Future deadlines do not count as work.
func (l *Loop[R]) Idle() bool {
	if !l.FrameClean() {
		return false
	}
	return l.Visible != nil && !l.Visible() || !l.Requested() && !l.HasPendingRAF()
}
