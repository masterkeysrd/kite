package gfx

import (
	"context"
	"sync"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/internal/engine"
)

type appLoop struct {
	mu      sync.Mutex
	wake    chan struct{}
	macro   []func()
	micro   []func()
	closed  bool
	drained bool
	pool    *engine.Scheduler
	done    chan struct{}
	final   func()
}

var _ scheduler.Scheduler = (*appLoop)(nil)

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
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *appLoop) post(fn func()) { l.enqueue(fn) }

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

func (l *appLoop) checkpoint(fn func()) { l.QueueMicrotask(fn) }

func (l *appLoop) QueueMicrotask(fn func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.wake == nil && l.closed {
		return
	}
	l.micro = append(l.micro, fn)
	l.signal()
}

func (l *appLoop) QueueMacrotask(fn func()) { l.post(fn) }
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
			fn()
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
		return
	}
	a.schedule(a.startPanels)
}

func (a *App) startPanels() {
	if !a.accepting.Load() {
		return
	}
	a.mu.Lock()
	panels, trays := a.panels, a.trays
	a.mu.Unlock()
	for _, panel := range panels {
		if err := a.openPanel(panel, trays); err != nil {
			a.setErr(err)
			a.forceStop()
			return
		}
		a.startHost(panel.eng, panel)
	}
}

// Bind returns an app action shared by callers on different loops. Each
// result belongs to the loop carried by that invocation's context.
func (a *App) Bind(
	fn func() *promise.Promise[promise.None],
) func(context.Context) *promise.Promise[promise.None] {
	invoke := func(context.Context) *promise.Promise[promise.None] { return fn() }
	return func(ctx context.Context) *promise.Promise[promise.None] {
		return a.invoke(ctx, invoke)
	}
}

func (a *App) invoke(
	ctx context.Context,
	fn func(context.Context) *promise.Promise[promise.None],
) *promise.Promise[promise.None] {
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
func (a *App) Update(ctx context.Context, fn func()) *promise.Promise[promise.None] {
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
	app *App
	ctx context.Context
}

// Invoke runs fn as an app task. Its window-owned result follows the promise
// returned by fn. The task must not await.
func (b AppBridge) Invoke(
	fn func(context.Context) *promise.Promise[promise.None],
) *promise.Promise[promise.None] {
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

// App returns the bridge for imperative callbacks on this window's loop.
func (w *WindowHandle) App() AppBridge { return w.bridge() }

func (s *surface) bridge() AppBridge {
	ctx := scheduler.WithTask(context.Background(), s.eng.Scheduler())
	return AppBridge{app: s.app, ctx: ctx}
}
