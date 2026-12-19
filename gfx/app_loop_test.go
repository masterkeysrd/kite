package gfx

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/testutil"
)

type failingOpenBackend struct {
	*runFakeApp
	failure error
}

var _ backend.Backend = (*failingOpenBackend)(nil)

func (b *failingOpenBackend) CreateWindow(
	backend.WindowOptions, backend.Inbox,
) (backend.Window, error) {
	return nil, b.failure
}

func TestAppListenerCheckpoint(t *testing.T) {
	for _, kind := range []event.EventType{
		event.EventQuitRequest,
		event.EventStop,
		event.EventTrayChange,
		event.EventAppMenuChange,
	} {
		t.Run(string(kind), func(t *testing.T) {
			app, err := New(newLifecycleBackend(backend.Traits{}), AppConfig{})
			if err != nil {
				t.Fatal(err)
			}

			var order string
			app.AddEventListener(kind, func(ev event.Event) {
				if ev.Bubbles() || ev.Target() != app || ev.CurrentTarget() != app {
					t.Errorf("unexpected app event: %v", ev)
				}
				order += "a"
				app.callbacks.QueueMicrotask(func() { order += "micro" })
			})
			app.AddEventListener(kind, func(event.Event) { order += "b" })
			app.SetMenu(Menu{})
			app.handleAppEvents([]backend.RawEvent{&backend.RawTraySupportEvent{Supported: true}})
			app.Quit()
			if err := app.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			if order != "amicrob" {
				t.Errorf("callback order = %q, want amicrob", order)
			}
		})
	}
}

func TestTargetRegistrationAllocations(t *testing.T) {
	app, err := New(newLifecycleBackend(backend.Traits{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	win := app.CreateWindow(WindowConfig{})
	t.Cleanup(win.Destroy)
	allocations := func(target event.EventTarget) float64 {
		const runs = 100

		return testing.AllocsPerRun(runs, func() {
			target.AddEventListener(event.EventCloseRequest, func(event.Event) {}).Cancel()
		})
	}

	want := allocations(new(internaldom.Target))
	for _, target := range []event.EventTarget{app, win} {
		ev := event.New("identity", event.Init{})
		target.DispatchEvent(ev)
		if ev.Target() != target || ev.CurrentTarget() != target {
			t.Errorf("%T returned a different event target", target)
		}
		if got := allocations(target); got != want {
			t.Errorf("%T registration allocations = %v, bare target = %v", target, got, want)
		}
	}
}

func TestStartOpenFailure(t *testing.T) {
	native := errors.New("creation failed")
	for _, tc := range []struct {
		name   string
		want   error
		events int
	}{
		{"immediate", ErrDestroyed, 0},
		{"native", native, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := New(&failingOpenBackend{newRunFakeApp(), native}, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			w := app.TestWindow(WindowConfig{})
			events := 0
			w.AddEventListener(event.EventOpenError, func(event.Event) { events++ })
			w.AddEventListener(event.EventOpenError, func(ev event.Event) {
				if ev.Target() != w || events != 1 {
					t.Errorf("unexpected openerror: %v, count %d", ev, events)
				}
			}, event.Once())
			if tc.want == ErrDestroyed {
				w.Destroy()
			}
			if err := app.Run(t.Context()); !errors.Is(err, tc.want) || events != tc.events {
				t.Errorf("Run = %v, openerror count = %d", err, events)
			}
		})
	}
}

func TestWindowAppBridge(t *testing.T) {
	app, err := New(headless.New(headless.Config{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	main := app.TestWindow(WindowConfig{})
	settings := app.CreateWindow(WindowConfig{})
	open := app.Bind(settings.Open)
	posted := false
	invoke := func(ctx context.Context) *promise.Void {
		if !posted || !settings.isOpen() {
			t.Error("invoke ran before post or bound open")
		}
		if _, err := settings.Open().Await(ctx); !errors.Is(err, promise.ErrAwaitOnLoop) {
			t.Errorf("task Await = %v", err)
		}
		return settings.Open()
	}
	run := func(ctx context.Context) error {
		defer app.Quit()
		bridge := main.App()
		bridge.Post(func() { posted = true })
		if _, err := open(ctx).Await(ctx); err != nil {
			t.Errorf("bound open: %v", err)
			return err
		}
		if _, err := bridge.Invoke(invoke).Await(ctx); err != nil {
			t.Errorf("invoke: %v", err)
		}
		return nil
	}
	main.Post(func() {
		promise.Go(main.App().ctx, run)
	})
	if err := app.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestAppBridgeTrayChange(t *testing.T) {
	driver := headless.NewDriver(headless.DriverConfig{})
	mem := tray.NewMemoryTray()
	driver.BindTray(mem)
	app, err := New(headless.New(headless.Config{Driver: driver}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}

	win := app.TestWindow(WindowConfig{})
	item := app.CreateTray(TrayConfig{})
	var calls int
	var cancel func()
	bridge := win.App()
	notify := func() {
		calls++
		if win.Body() == nil || item.Tray() != mem {
			t.Error("tray notification lost the document or registered item")
		}
		if calls == 1 {
			if !win.Platform().SupportsTray() {
				t.Error("missing initial backend tray availability")
			}
			bridge.Post(func() {
				app.handleAppEvents([]backend.RawEvent{&backend.RawTraySupportEvent{}})
			})

			return
		}

		if win.Platform().SupportsTray() {
			t.Error("tray support did not refresh")
		}
		cancel()
		bridge.Post(func() {
			app.emit(event.EventTrayChange)
			win.Post(app.Quit)
		})
	}
	win.Post(func() { cancel = bridge.OnTrayChange(notify) })

	if err := app.Run(t.Context()); err != nil || calls != 2 {
		t.Fatalf("Run = %v, tray notifications = %d, want 2", err, calls)
	}
}

type callerLoop struct{ tasks testutil.FIFO }

var _ scheduler.Scheduler = (*callerLoop)(nil)

func (*callerLoop) RunBackground(func(context.Context)) bool { return false }
func (*callerLoop) Spawn(func(context.Context)) bool         { return false }
func (*callerLoop) IsStopped() bool                          { return false }
func (l *callerLoop) QueueMicrotask(fn func())               { l.tasks.Push(fn, func() {}) }
func (l *callerLoop) QueueMacrotask(fn func())               { l.tasks.Push(fn, func() {}) }

func TestBindCallerLoops(t *testing.T) {
	app, err := New(headless.New(headless.Config{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	var windows [2]callerLoop
	var calls [2]int
	actions := 0
	bound := app.Bind(func() *promise.Void {
		actions++
		return promise.Resolved(promise.None{})
	})
	invoke := func(i int) {
		ctx := scheduler.WithScheduler(t.Context(), &windows[i])
		bound(ctx).Finally(func() { calls[i]++ })
	}
	app.OnStart(func(ctx context.Context) error {
		for i := range windows {
			windows[i].QueueMacrotask(func() { invoke(i) })
			windows[i].tasks.Drain()
		}
		_, err := bound(ctx).Await(ctx)
		app.Quit()
		return err
	})
	if err := app.Run(t.Context()); err != nil || actions != 3 || calls != [2]int{} {
		t.Fatalf("Run = %v, actions = %d, callbacks = %v", err, actions, calls)
	}
	for i := range windows {
		windows[i].tasks.Drain()
		if calls[i] != 1 || calls[1] != i {
			t.Errorf("after window %d: callbacks = %v", i, calls)
		}
	}
}

func TestBindTwoWindows(t *testing.T) {
	app, err := New(headless.New(headless.Config{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	failure := errors.New("action rejected")
	bound := app.Bind(func() *promise.Void {
		calls++
		return promise.RejectedPromise[promise.None](failure)
	})
	var replies atomic.Int32
	receive := func(err error) {
		if !errors.Is(err, failure) {
			t.Errorf("bound action: %v", err)
		}
		if replies.Add(1) == 2 {
			app.Quit()
		}
	}
	for range 2 {
		w := app.TestWindow(WindowConfig{})
		w.Post(func() { bound(w.App().ctx).Catch(receive) })
	}
	if err := app.Run(t.Context()); err != nil || calls != 2 || replies.Load() != 2 {
		t.Errorf("Run = %v, calls = %d, replies = %d", err, calls, replies.Load())
	}
}

func TestUpdateOrder(t *testing.T) {
	for _, target := range []string{"app", "window"} {
		t.Run(target, func(t *testing.T) { exerciseUpdates(t, target) })
	}
}

func exerciseUpdates(t *testing.T, target string) {
	t.Helper()
	app, err := New(headless.New(headless.Config{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	w := app.CreateWindow(WindowConfig{})
	post, update := app.callbacks.post, app.Update
	if target == "window" {
		post, update = w.Post, w.Update
	}
	var sequence string
	var count int
	const copies = 128
	increment := func() { count++ }
	stress := func(task context.Context) *promise.Void {
		copied := func() {
			p := update(task, increment)
			if _, err := p.Await(task); !errors.Is(err, promise.ErrAwaitOnLoop) {
				t.Errorf("copied task: %v", err)
			}
		}
		return promise.Go(task, func(worker context.Context) error {
			var group sync.WaitGroup
			for range copies {
				group.Go(copied)
			}
			group.Wait()
			_, err := update(worker, increment).Await(worker)
			return err
		})
	}
	first := func() { sequence += "A" }
	second := func() { sequence += "B" }
	third := func() { sequence += "C" }
	app.OnStart(func(ctx context.Context) error {
		defer app.Quit()
		if _, err := w.Open().Await(ctx); err != nil {
			return err
		}
		post(first)
		update(ctx, second)
		post(third)
		_, err := w.App().Invoke(stress).Await(ctx)
		return err
	})
	if err := app.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if count != copies+1 || sequence != "ABC" {
		t.Errorf("count=%d order=%q", count, sequence)
	}
}

func TestRunJoinsWorkers(t *testing.T) {
	synctest.Test(t, exerciseShutdown)
}

func exerciseShutdown(t *testing.T) {
	fake := headless.New(headless.Config{})
	app, err := New(fake, AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	w := app.CreateWindow(WindowConfig{})
	started := make(chan struct{}, 2)
	var stopped atomic.Int32
	pending, _ := promise.Deferred[int](t.Context())
	job := func(ctx context.Context) error {
		started <- struct{}{}
		if _, err := pending.Await(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
		stopped.Add(1)
		return nil
	}
	w.Post(func() { promise.Go(w.App().ctx, job) })
	frame := func(time.Time) { app.Quit() }
	request := func() { w.RequestAnimationFrame(frame) }
	app.OnStart(func(ctx context.Context) error {
		if _, err := w.Open().Await(ctx); err != nil {
			return err
		}
		promise.Go(ctx, job)
		<-started
		<-started
		if _, err := w.Update(ctx, request).Await(ctx); err != nil {
			return err
		}

		<-ctx.Done()
		stopped.Add(1)
		return nil
	})
	before := runtime.NumGoroutine()
	if err := app.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := stopped.Load(); got != 3 {
		t.Errorf("joined %d workers, want 3", got)
	}
	synctest.Wait()
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("goroutines before Run: %d, after: %d", before, after)
	}
}
