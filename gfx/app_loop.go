package gfx

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

type listeners interface{ internaldom.ListenerStorage }

type appLoop struct {
	scratch  internaldom.DispatchScratch
	taskCtx  context.Context
	depth    int
	checking bool
	active   atomic.Bool
	mu       sync.Mutex
	wake     chan struct{}
	macro    []func()
	micro    []func()
	closed   bool
	drained  bool
	pool     *engine.Scheduler
	done     chan struct{}
	final    func()
	activity *engine.Activity
}

var _ scheduler.Scheduler = (*appLoop)(nil)
var _ event.EventTarget = (*App)(nil)

func (a *App) emit(typ event.EventType) event.Event {
	ev := event.New(typ, event.Init{
		Cancelable: typ == event.EventQuitRequest,
	})
	internaldom.FireLocal(a.eventState(), ev, a)

	return ev
}

func (a *App) DispatchEvent(ev event.Event) bool {
	return internaldom.DispatchLocal(a.eventState(), ev, a)
}

func (a *App) eventState() internaldom.DispatchState {
	a.checkRegistration()
	l := &a.callbacks
	state := internaldom.DispatchState{DispatchScratch: &l.scratch, Context: l.taskCtx}
	if l.taskCtx != nil {
		state.Scope = l
	}

	return state
}

func (l *appLoop) AssertInTask() {
	if !l.active.Load() {
		panic("application listener outside app task")
	}
}

func (l *appLoop) InvokeListener(fn event.Listener, ev event.Event) {
	l.depth++
	defer l.leaveListener()
	fn(ev)
}

func (l *appLoop) Invoke(fn func()) {
	l.depth++
	defer l.leaveListener()
	fn()
}

func (l *appLoop) leaveListener() {
	l.depth--
	if l.depth != 0 || l.checking {
		return
	}

	l.checking = true
	defer func() { l.checking = false }()
	for {
		l.mu.Lock()
		if len(l.micro) == 0 {
			l.mu.Unlock()

			return
		}
		fn := popTask(&l.micro)
		l.mu.Unlock()
		fn()
	}
}

func (l *appLoop) start() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.wake = make(chan struct{}, 1)
	l.done = make(chan struct{})
	l.pool = engine.NewScheduler(2, engine.RealClock(), 0, nil)
	l.signal()
	go l.run()
}

func (l *appLoop) signal() {
	l.activity.Busy()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *appLoop) post(fn func()) {
	l.enqueue(fn)
}

func (l *appLoop) enqueue(fn func()) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return false
	}
	l.macro = append(l.macro, fn)
	l.signal()
	return true
}

func (l *appLoop) checkpoint(fn func()) {
	l.QueueMicrotask(fn)
}

func (l *appLoop) QueueMicrotask(fn func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.wake == nil && l.closed {
		return
	}
	l.micro = append(l.micro, fn)
	l.signal()
}

func (l *appLoop) QueueMacrotask(fn func()) {
	l.post(fn)
}

func (l *appLoop) IsStopped() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed && l.wake == nil
}

func (l *appLoop) Spawn(fn func(context.Context)) bool {
	return l.pool.Spawn(fn)
}

func (l *appLoop) RunBackground(fn func(context.Context)) bool {
	return l.pool.RunBackground(fn)
}

func (l *appLoop) run() {
	defer close(l.done)
	for range l.wake {
		for {
			fn, done := l.take()
			if done {
				return
			}
			if fn == nil {
				break
			}
			l.activity.Task("app callback")
			l.active.Store(true)
			fn()
			l.active.Store(false)
		}
	}
}

func (l *appLoop) take() (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.micro) > 0 {
		return popTask(&l.micro), false
	}
	if len(l.macro) > 0 {
		return popTask(&l.macro), false
	}
	if !l.drained {
		if l.activity != nil {
			l.activity.Rest(func() bool { return true })
		}
		return nil, false
	}
	if l.final != nil {
		fn := l.final
		l.final = nil
		return fn, false
	}
	l.wake = nil
	return nil, true
}

func popTask(queue *[]func()) func() {
	fn := (*queue)[0]
	(*queue)[0] = nil
	*queue = (*queue)[1:]
	return fn
}

func (l *appLoop) finish(fn func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	l.pool.Cancel()
	l.final = fn
	go l.drainWorkers()
}

func (l *appLoop) drainWorkers() {
	l.pool.Wait()
	l.mu.Lock()
	l.drained = true
	l.signal()
	l.mu.Unlock()
}

func (a *App) startUser() {
	a.callbacks.Spawn(a.runStartup)
}

func (a *App) runStartup(context.Context) {
	if err := a.life.start(a.life.ctx); err != nil {
		a.setErr(err)
		a.schedule(a.forceStop)
	}
}

// Bind returns an app action shared by callers on different loops. Each
// result belongs to the loop carried by that invocation's context.
func (a *App) Bind(fn func() *promise.Void) func(context.Context) *promise.Void {
	invoke := func(context.Context) *promise.Void { return fn() }
	return func(ctx context.Context) *promise.Void {
		return a.invoke(ctx, invoke)
	}
}

func (a *App) invoke(ctx context.Context, fn func(context.Context) *promise.Void) *promise.Void {
	p, done := promise.Deferred[promise.None](ctx)
	success := func(value promise.None) { done(value, nil) }
	failure := func(err error) { done(promise.None{}, err) }
	run := func() {
		if err := ctx.Err(); err != nil {
			failure(err)
			return
		}
		fn(scheduler.WithTask(a.life.ctx, &a.callbacks)).Then(success, failure)
	}
	if a == nil || !a.accepting.Load() || !a.callbacks.enqueue(run) {
		failure(errNotRunning)
	}
	return p
}

// Update queues fn on the app loop. The result belongs to the caller's loop.
func (a *App) Update(ctx context.Context, fn func()) *promise.Void {
	p, done := promise.Deferred[promise.None](ctx)
	if a == nil || !a.accepting.Load() || !a.callbacks.enqueue(updateTask(ctx, fn, done)) {
		done(promise.None{}, errNotRunning)
	}
	return p
}

func updateTask(ctx context.Context, fn func(), done func(promise.None, error)) func() {
	return func() {
		err := ctx.Err()
		if err == nil {
			fn()
		}
		done(promise.None{}, err)
	}
}

// AppBridge posts app actions and routes answers to one window's loop.
type AppBridge struct {
	stepped event.EventTarget
	app     *App
	ctx     context.Context
}

// Invoke runs fn as an app task. Its window-owned result follows the promise
// returned by fn. The task must not await.
func (b AppBridge) Invoke(
	fn func(context.Context) *promise.Void,
) *promise.Void {
	ctx := b.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return b.app.invoke(ctx, fn)
}

// Post schedules fn on the app loop without waiting for an answer.
func (b AppBridge) Post(fn func()) {
	if b.app != nil && fn != nil {
		b.app.callbacks.post(fn)
	}
}

// OnTrayChange posts fn to the document loop after subscription and on each
// app traychange. Call and cancel on the document loop. Neither waits for the app.
func (b AppBridge) OnTrayChange(fn func()) func() {
	if fn == nil || b.ctx == nil {
		return func() {}
	}

	loop := scheduler.FromContext(b.ctx)
	var cancelled atomic.Bool
	notify := func(event.Event) {
		loop.QueueMacrotask(func() {
			if !cancelled.Load() {
				fn()
			}
		})
	}
	if b.stepped != nil {
		sub := b.stepped.AddEventListener(event.EventTrayChange, notify)
		notify(nil)

		return func() {
			cancelled.Store(true)
			sub.Cancel()
		}
	}

	var sub event.Subscription
	b.Post(func() {
		sub = b.app.AddEventListener(event.EventTrayChange, notify)
		notify(nil)
	})

	return func() {
		cancelled.Store(true)
		b.Post(func() { sub.Cancel() })
	}
}

// App returns the bridge for callbacks on this window or panel's loop.
func (s *surface) App() AppBridge {
	ctx := scheduler.WithTask(context.Background(), s.host.Scheduler())
	bridge := AppBridge{app: s.app, ctx: ctx}
	bridge.stepped = runtime.SteppedApplication(s.host)

	return bridge
}
