package frameloop

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/internal/trace"
)

// FrameRunner renders a document when it has pending work or a frame request.
type FrameRunner interface {
	NeedsFrame() bool
	Render(*trace.Tracer) error
}

type Scheduler interface {
	DrainMacrotasks(budget int)
	DrainMicrotasks()
}

type FrameLoop struct {
	Runner          FrameRunner
	Clock           interface{ Now() time.Time }
	Scheduler       Scheduler
	MacroTaskBudget int
	Requested       func() bool
	AfterFrame      func()
	Done            <-chan struct{}
	rafMu           sync.Mutex
	rafCallbacks    []*rafEntry
	rafBatch        []*rafEntry
}

// Frame drains scheduled work and returns any error from rendering the frame.
func (l *FrameLoop) Frame(tracer *trace.Tracer) error {
	defer tracer.BeginThread("Frame", 1)()
	endTasks := tracer.Begin("Phase:Tasks")
	l.Scheduler.DrainMacrotasks(l.MacroTaskBudget)
	l.Scheduler.DrainMicrotasks()
	endTasks()
	ranRAF := l.runAnimationFrames(tracer)
	if !l.Runner.NeedsFrame() && !l.Requested() && !ranRAF && !l.HasPendingRAF() {
		return nil
	}
	err := l.Runner.Render(tracer)
	l.AfterFrame()
	return err
}

func (l *FrameLoop) runAnimationFrames(tracer *trace.Tracer) bool {
	l.rafMu.Lock()
	if len(l.rafCallbacks) == 0 {
		l.rafMu.Unlock()
		return false
	}
	l.rafBatch = append(l.rafBatch[:0], l.rafCallbacks...)
	clear(l.rafCallbacks)
	l.rafCallbacks = l.rafCallbacks[:0]
	l.rafMu.Unlock()
	batch := l.rafBatch
	defer func() {
		clear(l.rafBatch)
		l.rafBatch = l.rafBatch[:0]
	}()
	ranRAF := false
	if tracer != nil {
		defer tracer.BeginWithArgs("Phase:RAF", map[string]any{"count": len(batch)})()
	}
	now := l.Clock.Now()
	for _, entry := range batch {
		select {
		case <-l.Done:
			return ranRAF
		default:
		}
		if fn := entry.fn.Swap(nil); fn != nil {
			(*fn)(now)
			ranRAF = true
		}
	}
	return ranRAF
}

func (l *FrameLoop) ClearRAF() {
	l.rafMu.Lock()
	defer l.rafMu.Unlock()
	for _, entry := range l.rafCallbacks {
		entry.fn.Store(nil)
	}
	l.rafCallbacks = nil
}

type rafEntry struct {
	fn atomic.Pointer[func(time.Time)]
}

func (l *FrameLoop) RequestAnimationFrame(fn func(time.Time)) func() {
	if fn == nil {
		return trace.Noop()
	}
	l.rafMu.Lock()
	select {
	case <-l.Done:
		l.rafMu.Unlock()
		return trace.Noop()
	default:
	}
	entry := &rafEntry{}
	entry.fn.Store(&fn)
	l.rafCallbacks = append(l.rafCallbacks, entry)
	l.rafMu.Unlock()
	return func() { entry.fn.Store(nil) }
}

func (l *FrameLoop) HasPendingRAF() bool {
	l.rafMu.Lock()
	defer l.rafMu.Unlock()
	for _, entry := range l.rafCallbacks {
		if entry.fn.Load() != nil {
			return true
		}
	}
	l.rafCallbacks = nil
	return false
}
