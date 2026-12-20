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
	// NeedsFrame reports pending pipeline work on the loop.
	NeedsFrame() bool
	// Render submits one frame on the loop and reports any failure.
	Render(*trace.Tracer) error
}

// TaskQueue owns the document's foreground work.
type TaskQueue interface {
	// QueueMacrotask queues foreground work from any goroutine.
	QueueMacrotask(func())
	// HasPendingTasks reports queued work to the owning loop.
	HasPendingTasks() bool
	// drainMacrotasks runs up to the given budget on the owning loop.
	drainMacrotasks(int, taskInvoker)
	// drainMicrotasks runs queued microtasks to exhaustion on the loop.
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
	taskScope

	// Document work and frame scheduling.
	*Inbox[R]
	Runner FrameRunner
	Clock  FrameTime
	Driver FrameDriver
	// Pacer is nil when neither deadlines nor frame throttling apply.
	Pacer FramePacer
	// Preparation is nil for hosts without resize or animation steps.
	Preparation     FramePreparation
	Scheduler       TaskQueue
	MacroTaskBudget int
	done            atomic.Pointer[<-chan struct{}]
	Input           <-chan R
	Handler         InputHandler[R]

	// Pending frame and callback state.
	hasToken     bool
	scroll       []func()
	coalesced    []R
	rafPending   atomic.Pointer[rafEntry]
	rafMu        sync.Mutex
	rafCallbacks []*rafEntry
	rafBatch     []*rafEntry
	depth        int
	checking     bool

	selectionPending bool
	timeouts         internaldom.Timeouts
	timeoutSession   uint64
	scratch          internaldom.DispatchScratch
	TaskContext      context.Context
}

var _ taskInvoker = (*Loop[any])(nil)

// SetDone publishes the stop signal before or between runs. Other goroutines
// can still post tasks and request frames while the host changes sessions.
func (l *Loop[R]) SetDone(done <-chan struct{}) {
	l.done.Store(&done)
}

func (l *Loop[R]) doneChan() <-chan struct{} {
	if done := l.done.Load(); done != nil {
		return *done
	}
	return nil
}

// ResetInput drops a stopped loop's native input and its unused frame token.
func (l *Loop[R]) ResetInput() {
	l.mu.Lock()
	l.token = Discrete
	l.discrete, l.Inbox.continuous, l.batch = nil, nil, nil
	l.motion, l.motionBatch = nil, nil
	l.freeMotion, l.returnedMotion = nil, nil
	l.head, l.pendingButtons = 0, 0
	l.mu.Unlock()
	l.hasToken = false
}

// DrainSetup runs the opening snapshot on the loop before load or input.
func (l *Loop[R]) DrainSetup(n int) {
	for {
		if l.Driver.FrameState().Paused {
			select {
			case <-l.doneChan():
				return
			case <-l.signal:
				continue
			}
		}
		l.Checkpoint()
		if n == 0 {
			return
		}
		l.Scheduler.drainMacrotasks(1, l)
		n--
	}
}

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

// DispatchState lends the loop's scratch and callback scope to one dispatch.
func (l *Loop[R]) DispatchState() internaldom.DispatchState {
	return internaldom.DispatchState{DispatchScratch: &l.scratch, Scope: l, Context: l.TaskContext}
}

// DispatchHost treats an engine-posted notification as a top-level event,
// even when the engine uses a macrotask to deliver it.
func (l *Loop[R]) DispatchHost(host event.EventTarget, ev event.Event) {
	outer := l.depth
	l.depth = 0
	defer func() { l.depth = outer }()

	internaldom.FireLocal(l.DispatchState(), ev, host)
}

// InvokeListener runs a listener in the loop's callback scope.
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
	case <-l.doneChan():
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
		merged = l.Handler.Coalesce(key, raw)
	}
	if key.Kind != Wheel || len(raw) == 1 || l.Handler.Classify(merged).Kind == Wheel {
		l.coalesced = raw
		l.Handler.Dispatch(merged)
		l.coalesced = nil
	}
	for _, r := range raw {
		l.Handler.Release(r)
	}
}

func (l *Loop[R]) task() {
	activity := l.observe()
	activity.Task("macrotask")
	if task, ok := l.next(); ok {
		activity.Task("input dispatch")
		for _, group := range task.before {
			l.continuous(group.key, group.raw)
		}
		l.recycleMotion(task.before)
		l.Handler.Dispatch(task.raw)
		l.Handler.Release(task.raw)
	} else {
		l.Scheduler.drainMacrotasks(1, l)
	}
	l.Checkpoint()
}

// frameDue returns the rendering decision and the next timer delay. A zero
// delay without a frame means only a task or an external wake can make progress.
func (l *Loop[R]) frameDue() (bool, time.Duration) {
	state := l.Driver.FrameState()
	if state.Hidden || state.Paused {
		return false, 0
	}
	if state.TokenRequired {
		l.mu.Lock()
		token := l.token
		l.token = Discrete
		l.mu.Unlock()
		if token == RepaintToken {
			l.Driver.Repaint()
			state.Requested = true
		}
		l.hasToken = l.hasToken || token != Discrete
		if !l.hasToken {
			return false, 0
		}
	}
	wanted := state.Requested || l.Runner.NeedsFrame() || len(l.scroll) != 0 || l.HasPendingRAF()
	if !wanted && l.Inbox != nil {
		_, wanted = l.pending()
	}
	if l.Pacer == nil {
		return wanted, 0
	}

	if !wanted {
		at := l.Pacer.Deadline()
		if at.IsZero() {
			return false, 0
		}
		if delay := at.Sub(l.Clock.Now()); delay > 0 {
			return false, delay
		}
	}
	if wait := l.Pacer.FrameDelay(); wait > 0 {
		return false, wait
	}

	return true, 0
}

func (l *Loop[R]) notifyScroll() {
	if len(l.scroll) == 0 {
		return
	}

	scroll := l.scroll
	l.scroll = nil
	for _, notify := range scroll {
		notify()
	}
}

func (l *Loop[R]) render(tracer *trace.Tracer) error {
	if l.Inbox != nil && l.dispatchContinuous(l.continuous) {
		if due, _ := l.frameDue(); !due {
			return nil
		}
	}
	l.hasToken = false
	if prep := l.Preparation; prep != nil {
		prep.BeforeFrame()
		l.notifyScroll()
		prep.Advance()
	} else if len(l.scroll) != 0 {
		l.notifyScroll()
	}
	if l.rafPending.Load() != nil {
		l.runAnimationFrames(tracer)
	}
	err := l.Runner.Render(tracer)
	l.Driver.AfterFrame()
	return err
}

// Frame steps a manually driven host through its task budget and one rendering
// opportunity. Each queued task has its own microtask checkpoint.
func (l *Loop[R]) Frame(tracer *trace.Tracer) error {
	if checkTasks && l.taskScope.enter() {
		defer l.taskScope.leave()
	}
	var end func()
	if tracer != nil {
		defer tracer.BeginThread("Frame", 1)()
		end = tracer.Begin("Phase:Tasks")
	}
	l.queueTimeouts()
	var tasks bool
	if l.Inbox != nil {
		tasks, _ = l.pending()
	}
	if tasks {
		l.task()
	} else if l.Scheduler.HasPendingTasks() {
		l.Checkpoint()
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
	if checkTasks {
		l.taskScope.enter()
		defer l.taskScope.leave()
	}
	tracer := l.Driver.Tracer()
	defer tracer.BeginThread("Frame", 1)()
	end := tracer.Begin("Phase:Tasks")
	l.queueTimeouts()
	l.task()
	end()
	select {
	case <-l.doneChan():
		return 0, nil
	default:
	}
	due, delay := l.frameDue()
	if due {
		l.observe().Task("render frame")
		if err := l.render(tracer); err != nil {
			return 0, err
		}
		due, delay = l.frameDue()
		if due {
			l.Wake()
		}
	}
	if a := l.observe(); a != nil && !due {
		a.Rest(l.Idle)
	}
	return delay, nil
}

// RunLifecycle runs host setup or teardown on the document goroutine outside Run.
func (l *Loop[R]) RunLifecycle(fn func()) {
	if checkTasks && l.taskScope.enter() {
		defer l.taskScope.leave()
	}
	fn()
}

// Run processes one task per turn until cancellation, shutdown or input EOF.
func (l *Loop[R]) Run(ctx context.Context) error {
	if checkTasks {
		l.taskScope.leave()
	}
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.doneChan():
			return nil
		default:
		}
		if more, err := l.runTurn(ctx, timer); !more {
			return err
		}
	}
}

func (l *Loop[R]) runTurn(ctx context.Context, timer *time.Timer) (bool, error) {
	if l.Driver.FrameState().Paused {
		return l.wait(ctx, nil, nil)
	}
	if !l.receivePending() {
		return false, nil
	}
	delay, err := l.turn()
	if err != nil {
		return false, err
	}
	if tasks, _ := l.pending(); tasks || l.Scheduler.HasPendingTasks() {
		return true, nil
	}
	var tick <-chan time.Time
	delay = l.wakeDelay(delay)
	if delay > 0 {
		timer.Reset(delay)
		tick = timer.C
	}
	return l.wait(ctx, l.Input, tick)
}

func (l *Loop[R]) receivePending() bool {
	if tasks, _ := l.pending(); tasks {
		return true
	}
	select {
	case raw, ok := <-l.Input:
		if !ok {
			return false
		}
		l.receive(raw)
	default:
	}
	return true
}

func (l *Loop[R]) wait(ctx context.Context, input <-chan R, tick <-chan time.Time) (bool, error) {
	if a := l.observe(); a != nil {
		defer a.Busy()
	}
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-l.doneChan():
		return false, nil
	case raw, ok := <-input:
		if !ok {
			return false, nil
		}
		l.receive(raw)
	case <-l.signal:
	case <-tick:
	}
	return true, nil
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
		case <-l.doneChan():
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
	case <-l.doneChan():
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
