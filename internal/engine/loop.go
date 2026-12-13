package engine

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/trace"
)

// FrameRunner renders a document when it has pending work or a frame request.
type FrameRunner interface {
	NeedsFrame() bool
	Render(*trace.Tracer) error
}

// TaskQueue owns the document's foreground work.
type TaskQueue interface {
	QueueMacrotask(func())
	HasPendingTasks() bool
	drainMacrotasks(int, taskInvoker)
	drainMicrotasks(taskInvoker)
}

type taskInvoker interface {
	Invoke(func())
	Checkpoint()
	callbackDepth() *int
}

func (l *Loop[R]) callbackDepth() *int { return &l.depth }

// Loop owns one document. R is the port's raw event type.
type Loop[R any] struct {
	*Inbox[R]
	Runner          FrameRunner
	Clock           interface{ Now() time.Time }
	Scheduler       TaskQueue
	MacroTaskBudget int
	Requested       func() bool
	BeforeFrame     func()
	AfterFrame      func()
	Done            <-chan struct{}
	Period          time.Duration
	Tracer          func() *trace.Tracer
	Visible         func() bool
	Paused          func() bool
	Presented       func() uint64
	Input           <-chan R
	Dispatch        func(R)
	Coalesce        func(InputKey, []R) R
	Release         func(R)
	Advance         func()
	Deadline        func() time.Time

	lastFrame    time.Time
	inFlight     bool
	scroll       []func()
	coalesced    []R
	rafPending   atomic.Pointer[rafEntry]
	rafMu        sync.Mutex
	rafCallbacks []*rafEntry
	rafBatch     []*rafEntry
	depth        int
	checking     bool
}

var _ taskInvoker = (*Loop[any])(nil)
var _ internaldom.ScrollSteps = (*Loop[any])(nil)

// Checkpoint drains microtasks outside callbacks and active checkpoints.
func (l *Loop[R]) Checkpoint() {
	if l.depth != 0 || l.checking {
		return
	}
	l.checking = true
	defer func() { l.checking = false }()
	l.Scheduler.drainMicrotasks(l)
}

func (l *Loop[R]) leave() {
	l.depth--
	if l.depth == 0 {
		l.Checkpoint()
	}
}

// Invoke runs one task or observer in the document's callback scope.
func (l *Loop[R]) Invoke(fn func()) {
	l.depth++
	defer l.leave()
	fn()
}

// InvokeListener runs a document listener in the loop's callback scope.
func (l *Loop[R]) InvokeListener(fn event.Listener, e event.Event) {
	l.depth++
	defer l.leave()
	fn(e)
}

// PostMacro schedules one task without waiting for the owner goroutine.
func (l *Loop[R]) PostMacro(fn func()) {
	if fn == nil {
		return
	}
	select {
	case <-l.Done:
		return
	default:
	}
	l.Scheduler.QueueMacrotask(fn)
	l.Wake()
}

// QueueScroll schedules a document notification after the resize steps.
func (l *Loop[R]) QueueScroll(fn func()) {
	l.scroll = append(l.scroll, fn)
	l.Wake()
}

// Coalesced returns the original samples for the current continuous dispatch.
// The slice and its entries are valid only during dispatch.
func (l *Loop[R]) Coalesced() []R { return l.coalesced }

func (l *Loop[R]) continuous(key InputKey, raw []R) {
	merged := raw[len(raw)-1]
	if key.Kind == Wheel && len(raw) > 1 {
		merged = l.Coalesce(key, raw)
	}
	if key.Kind != Wheel || len(raw) == 1 || l.Classify(merged).Kind == Wheel {
		l.coalesced = raw
		l.Dispatch(merged)
		l.coalesced = nil
	}
	if l.Release != nil {
		for _, r := range raw {
			l.Release(r)
		}
	}
}

func (l *Loop[R]) task() {
	if raw, ok := l.next(); ok {
		if l.Classify(raw).Kind == FrameDone {
			l.inFlight = false
		}
		l.Dispatch(raw)
		if l.Release != nil {
			l.Release(raw)
		}
	} else {
		l.Scheduler.drainMacrotasks(1, l)
	}
	l.Checkpoint()
}

// frameDue returns the rendering decision and the next timer delay. A zero
// delay without a frame means only a task or an external wake can make progress.
func (l *Loop[R]) frameDue() (bool, time.Duration) {
	if l.inFlight || (l.Visible != nil && !l.Visible()) {
		return false, 0
	}
	wanted := l.Requested() || l.Runner.NeedsFrame() || len(l.scroll) != 0 || l.HasPendingRAF()
	if !wanted && l.Inbox != nil {
		_, wanted = l.pending()
	}
	var delay time.Duration
	if !wanted && l.Deadline != nil {
		if at := l.Deadline(); !at.IsZero() {
			delay = at.Sub(l.Clock.Now())
			wanted = delay <= 0
		}
	}
	if !wanted {
		return false, delay
	}
	if l.Period > 0 {
		if wait := l.Period - time.Since(l.lastFrame); wait > 0 {
			return false, wait
		}
	}
	return true, 0
}

func (l *Loop[R]) render(tracer *trace.Tracer) error {
	var before uint64
	if l.Presented != nil {
		before = l.Presented()
	}
	var started time.Time
	if l.Period > 0 {
		started = time.Now()
	}
	if l.Inbox != nil && l.dispatchContinuous(l.continuous) {
		if due, _ := l.frameDue(); !due {
			l.lastFrame = started
			return nil
		}
	}
	l.lastFrame = started
	if l.BeforeFrame != nil {
		l.BeforeFrame()
	}
	if len(l.scroll) != 0 {
		scroll := l.scroll
		l.scroll = nil
		for _, notify := range scroll {
			notify()
		}
	}
	if l.Advance != nil {
		l.Advance()
	}
	if l.rafPending.Load() != nil {
		l.runAnimationFrames(tracer)
	}
	err := l.Runner.Render(tracer)
	if l.Presented != nil {
		l.inFlight = l.Presented() != before
	}
	l.AfterFrame()
	return err
}

// Frame steps a manually driven host through its task budget and one rendering
// opportunity. Each queued task has its own microtask checkpoint.
func (l *Loop[R]) Frame(tracer *trace.Tracer) error {
	var end func()
	if tracer != nil {
		defer tracer.BeginThread("Frame", 1)()
		end = tracer.Begin("Phase:Tasks")
	}
	var tasks bool
	if l.Inbox != nil {
		tasks, _ = l.pending()
	}
	if tasks {
		l.task()
	} else if l.Scheduler.HasPendingTasks() {
		l.Scheduler.drainMacrotasks(l.MacroTaskBudget, l)
		l.Checkpoint()
	}
	if end != nil {
		end()
	}
	if due, _ := l.frameDue(); due {
		return l.render(tracer)
	}
	return nil
}

func (l *Loop[R]) turn() (time.Duration, error) {
	var tracer *trace.Tracer
	if l.Tracer != nil {
		tracer = l.Tracer()
	}
	defer tracer.BeginThread("Frame", 1)()
	end := tracer.Begin("Phase:Tasks")
	l.task()
	end()
	select {
	case <-l.Done:
		return 0, nil
	default:
	}
	due, delay := l.frameDue()
	if due {
		if err := l.render(tracer); err != nil {
			return 0, err
		}
		due, delay = l.frameDue()
		if due {
			l.Wake()
		}
	}
	return delay, nil
}

// Run processes one task per turn until cancellation, shutdown or input EOF.
func (l *Loop[R]) Run(ctx context.Context) error {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.Done:
			return nil
		default:
		}
		input := l.Input
		var delay time.Duration
		if l.Paused != nil && l.Paused() {
			input = nil
		} else {
			if tasks, _ := l.pending(); !tasks {
				select {
				case raw, ok := <-input:
					if !ok {
						return nil
					}
					l.receive(raw)
				default:
				}
			}
			var err error
			delay, err = l.turn()
			if err != nil {
				return err
			}
			if tasks, _ := l.pending(); tasks || l.Scheduler.HasPendingTasks() {
				continue
			}
		}
		var tick <-chan time.Time
		if delay > 0 {
			timer.Reset(delay)
			tick = timer.C
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.Done:
			return nil
		case raw, ok := <-input:
			if !ok {
				return nil
			}
			l.receive(raw)
		case <-l.signal:
		case <-tick:
		}
	}
}

func (l *Loop[R]) receive(first R) {
	const maxBatch = 64
	var batch [maxBatch]R
	batch[0] = first
	n := min(len(l.Input)+1, maxBatch)
	for i := 1; i < n; i++ {
		select {
		case raw, ok := <-l.Input:
			if !ok {
				l.PostBatch(batch[:i])
				return
			}
			batch[i] = raw
		default:
			l.PostBatch(batch[:i])
			return
		}
	}
	l.PostBatch(batch[:n])
}

func (l *Loop[R]) runAnimationFrames(tracer *trace.Tracer) {
	l.rafMu.Lock()
	l.rafBatch, l.rafCallbacks = l.rafCallbacks, l.rafBatch[:0]
	l.rafPending.Store(nil)
	l.rafMu.Unlock()
	batch := l.rafBatch
	if len(batch) == 0 {
		return
	}
	defer clear(batch)
	if tracer != nil {
		defer tracer.BeginWithArgs("Phase:RAF", map[string]any{"count": len(batch)})()
	}
	now := l.Clock.Now()
	for _, entry := range batch {
		select {
		case <-l.Done:
			return
		default:
		}
		if fn := entry.take(); fn != nil {
			l.invokeAnimation(fn, now)
		}
	}
}

func (l *Loop[R]) invokeAnimation(fn func(time.Time), now time.Time) {
	l.depth++
	defer l.leave()
	fn(now)
}

// ClearRAF releases all queued callbacks.
func (l *Loop[R]) ClearRAF() {
	l.rafMu.Lock()
	defer l.rafMu.Unlock()
	for _, entry := range l.rafCallbacks {
		entry.cancel()
	}
	l.rafCallbacks = nil
	l.rafPending.Store(nil)
}

type rafEntry struct {
	fn       atomic.Pointer[func(time.Time)]
	callback func(time.Time)
}

func (e *rafEntry) take() func(time.Time) {
	slot := e.fn.Swap(nil)
	if slot == nil {
		return nil
	}
	fn := *slot
	*slot = nil
	return fn
}

func (e *rafEntry) cancel() { e.take() }

// RequestAnimationFrame queues a cancellable one-shot callback.
func (l *Loop[R]) RequestAnimationFrame(fn func(time.Time)) func() {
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
	entry := &rafEntry{callback: fn}
	entry.fn.Store(&entry.callback)
	l.rafCallbacks = append(l.rafCallbacks, entry)
	l.rafPending.Store(entry)
	l.rafMu.Unlock()
	if l.Inbox != nil {
		l.Wake()
	}
	return entry.cancel
}

// HasPendingRAF reports whether a live callback needs a frame.
func (l *Loop[R]) HasPendingRAF() bool {
	pending := l.rafPending.Load()
	if pending == nil {
		return false
	}
	if pending.fn.Load() != nil {
		return true
	}
	l.rafMu.Lock()
	defer l.rafMu.Unlock()
	for _, entry := range l.rafCallbacks {
		if entry.fn.Load() != nil {
			l.rafPending.Store(entry)
			return true
		}
	}
	clear(l.rafCallbacks)
	l.rafCallbacks = l.rafCallbacks[:0]
	l.rafPending.Store(nil)
	return false
}
