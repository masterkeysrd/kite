package engine

import (
	"sync"
	"sync/atomic"
)

type activitySlot = atomic.Pointer[Activity]

// Activity passively reports loop transitions to a test harness. Without an
// observer, scheduling is unchanged and no idle checks run.
type Activity struct {
	mu       sync.Mutex
	version  uint64
	stopping bool
	busy     func()
	idle     func()
	task     atomic.Pointer[string]
}

// Task records the current work on the owner loop when observation is enabled.
func (a *Activity) Task(name string) {
	if a != nil {
		a.task.Store(&name)
	}
}

// Current returns the latest task label from any goroutine.
func (a *Activity) Current() string {
	if name := a.task.Load(); name != nil {
		return *name
	}

	return "startup"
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
	if version == a.version && !a.stopping {
		a.idle()
	}
	a.mu.Unlock()
}

// BeginShutdown marks this session busy from any goroutine until its observer
// is detached. Closing an idle popup bypasses the normal task queue.
func (in *Inbox[R]) BeginShutdown() {
	if a := in.activity.Load(); a != nil {
		a.mu.Lock()
		a.stopping = true
		a.mu.Unlock()
		a.Task("close document")
		a.Busy()
	}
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
	if l.Scheduler.HasPendingTasks() || l.TimeoutDue() {
		return false
	}
	visible := !l.Driver.FrameState().Hidden
	if l.Inbox != nil {
		tasks, samples := l.pending()
		if tasks || visible && samples {
			return false
		}
	}
	if !visible {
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
	state := l.Driver.FrameState()

	return state.Hidden || !state.Requested && !l.HasPendingRAF()
}
