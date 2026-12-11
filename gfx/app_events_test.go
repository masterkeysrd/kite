package gfx

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

func TestRouteByWindowID(t *testing.T) {
	tests := []struct {
		name    string
		events  []backend.Event
		forget  backend.WindowID
		wantOne int
		wantTwo int
	}{
		{
			name: "each window gets its own events",
			events: []backend.Event{
				{Window: 1, Raw: &backend.RawFocusInEvent{}},
				{Window: 2, Raw: &backend.RawFocusInEvent{}},
				{Window: 1, Raw: &backend.RawFocusOutEvent{}},
			},
			wantOne: 2,
			wantTwo: 1,
		},
		{
			name: "unknown windows are ignored",
			events: []backend.Event{
				{Window: 9, Raw: &backend.RawFocusInEvent{}},
				{Window: 1, Raw: &backend.RawFocusInEvent{}},
			},
			wantOne: 1,
		},
		{
			name: "a forgotten window gets nothing",
			events: []backend.Event{
				{Window: 1, Raw: &backend.RawFocusInEvent{}},
				{Window: 2, Raw: &backend.RawFocusInEvent{}},
			},
			forget:  2,
			wantOne: 1,
		},
		{
			name: "backend-wide events reach no window",
			events: []backend.Event{
				{Raw: &backend.RawTraySupportEvent{Supported: true}},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{}
			var one, two int
			a.handle(1, func(backend.RawEvent) { one++ }, nil)
			a.handle(2, func(backend.RawEvent) { two++ }, nil)
			if tc.forget != 0 {
				a.forget(tc.forget)
			}
			a.route(tc.events)
			if one != tc.wantOne || two != tc.wantTwo {
				t.Fatalf("window 1 got %d, window 2 got %d; want %d and %d",
					one, two, tc.wantOne, tc.wantTwo)
			}
		})
	}
}

func TestRouteRecordsTraySupport(t *testing.T) {
	a := &App{}
	a.route([]backend.Event{{Raw: &backend.RawTraySupportEvent{Supported: true}}})
	if !a.traySupported.Load() {
		t.Fatal("tray support = false after a Supported event")
	}
	a.route([]backend.Event{{Raw: &backend.RawTraySupportEvent{Supported: false}}})
	if a.traySupported.Load() {
		t.Fatal("tray support = true after an unsupported event")
	}
}

func TestCoalesceEvents(t *testing.T) {
	move := func(x float32, btn event.MouseButton) *backend.RawMouseEvent {
		return &backend.RawMouseEvent{X: x, Move: true, Button: btn}
	}
	resize := func(w float32) *backend.RawResizeEvent { return &backend.RawResizeEvent{Width: w} }
	ev := func(id backend.WindowID, raw backend.RawEvent) backend.Event {
		return backend.Event{Window: id, Raw: raw}
	}
	focus := &backend.RawFocusInEvent{}
	tests := []struct {
		name string
		in   []backend.Event
		want []backend.Event
	}{
		{
			"consecutive resizes of one window",
			[]backend.Event{ev(1, resize(1)), ev(1, resize(2)), ev(1, resize(3))},
			[]backend.Event{ev(1, resize(3))},
		},
		{
			"resizes of two windows stay apart",
			[]backend.Event{ev(1, resize(1)), ev(2, resize(2))},
			[]backend.Event{ev(1, resize(1)), ev(2, resize(2))},
		},
		{
			"pointer moves with the same button",
			[]backend.Event{ev(1, move(1, 0)), ev(1, move(2, 0))},
			[]backend.Event{ev(1, move(2, 0))},
		},
		{
			"pointer moves with different buttons",
			[]backend.Event{ev(1, move(1, event.ButtonLeft)), ev(1, move(2, 0))},
			[]backend.Event{ev(1, move(1, event.ButtonLeft)), ev(1, move(2, 0))},
		},
		{
			"a kind between two resizes keeps both",
			[]backend.Event{ev(1, resize(1)), ev(1, focus), ev(1, resize(2))},
			[]backend.Event{ev(1, resize(1)), ev(1, focus), ev(1, resize(2))},
		},
		{
			"key events are never merged",
			[]backend.Event{ev(1, &backend.RawKeyEvent{}), ev(1, &backend.RawKeyEvent{})},
			[]backend.Event{ev(1, &backend.RawKeyEvent{}), ev(1, &backend.RawKeyEvent{})},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := coalesceEvents(append([]backend.Event(nil), tc.in...))
			if len(got) != len(tc.want) {
				t.Fatalf("got %d events, want %d", len(got), len(tc.want))
			}
			for i, want := range tc.want {
				if got[i].Window != want.Window || !sameRaw(got[i].Raw, want.Raw) {
					t.Fatalf("event %d = %+v, want %+v", i, got[i], want)
				}
			}
		})
	}
}

func sameRaw(a, b backend.RawEvent) bool {
	switch x := a.(type) {
	case *backend.RawResizeEvent:
		y, ok := b.(*backend.RawResizeEvent)
		return ok && *x == *y
	case *backend.RawMouseEvent:
		y, ok := b.(*backend.RawMouseEvent)
		return ok && *x == *y
	case *backend.RawKeyEvent:
		y, ok := b.(*backend.RawKeyEvent)
		return ok && x.Up == y.Up
	case *backend.RawFocusInEvent:
		_, ok := b.(*backend.RawFocusInEvent)
		return ok
	}
	return false
}

type loopPoller struct {
	wake    chan struct{}
	inPoll  atomic.Bool
	mu      sync.Mutex
	pending []backend.Event
	polls   atomic.Int32
}

func newLoopPoller() *loopPoller { return &loopPoller{wake: make(chan struct{}, 1)} }

func (p *loopPoller) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *loopPoller) PollEvents(until time.Time, buf []backend.Event) []backend.Event {
	p.polls.Add(1)
	p.inPoll.Store(true)
	if !until.IsZero() {
		select {
		case <-p.wake:
		case <-time.After(time.Until(until)):
		}
	}
	p.inPoll.Store(false)
	p.mu.Lock()
	defer p.mu.Unlock()
	buf = append(buf, p.pending...)
	p.pending = nil
	return buf
}

func runLoop(a *App, p eventPoller) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.loop(p)
	}()
	return done
}

func waitDone(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestLoopRunsScheduledActionsOnTheLoop(t *testing.T) {
	a := &App{}
	p := newLoopPoller()
	done := runLoop(a, p)
	const n = 20
	var wg sync.WaitGroup
	var offLoop atomic.Int32
	var ran atomic.Int32
	for range n {
		wg.Go(func() {
			a.schedule(func() {
				if p.inPoll.Load() {
					offLoop.Add(1)
				}
				ran.Add(1)
			})
		})
	}
	wg.Wait()
	deadline := time.Now().Add(5 * time.Second)
	for ran.Load() < n && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	a.Quit()
	waitDone(t, done, "the loop to stop")
	if got := ran.Load(); got != n {
		t.Fatalf("ran %d scheduled actions, want %d", got, n)
	}
	if offLoop.Load() != 0 {
		t.Fatalf("%d actions ran while the loop was inside PollEvents", offLoop.Load())
	}
}

func TestDeadline(t *testing.T) {
	tests := []struct {
		name  string
		setup func(a *App)
		zero  bool
	}{
		{"idle waits", func(*App) {}, false},
		{"scheduled work does not wait", func(a *App) { a.schedule(func() {}) }, true},
		{"quit does not wait", func(a *App) { a.quit.Store(true) }, true},
		{"a wanted frame waits for the frame period", func(a *App) {
			a.wantFrame, a.lastStep = true, time.Now()
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{}
			tc.setup(a)
			got := a.deadline()
			if got.IsZero() != tc.zero {
				t.Fatalf("deadline() zero = %v, want %v", got.IsZero(), tc.zero)
			}
			if !tc.zero && !got.After(time.Now().Add(-time.Second)) {
				t.Fatalf("deadline() = %v, want a time that is not long past", got)
			}
		})
	}
}

func TestLoopRoutesEventsInOrderAndIgnoresUnknownWindows(t *testing.T) {
	a := &App{}
	p := newLoopPoller()
	var mu sync.Mutex
	var got []backend.WindowID
	record := func(id backend.WindowID) func(backend.RawEvent) {
		return func(backend.RawEvent) {
			mu.Lock()
			got = append(got, id)
			mu.Unlock()
		}
	}
	a.handle(1, record(1), nil)
	a.handle(2, record(2), nil)
	p.pending = []backend.Event{
		{Window: 2, Raw: &backend.RawFocusInEvent{}},
		{Window: 9, Raw: &backend.RawFocusInEvent{}},
		{Window: 1, Raw: &backend.RawFocusInEvent{}},
	}
	done := runLoop(a, p)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n == 2 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	a.Quit()
	waitDone(t, done, "the loop to stop")
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0] != 2 || got[1] != 1 {
		t.Fatalf("routed windows = %v, want [2 1]", got)
	}
}

func TestLoopStepsFrames(t *testing.T) {
	a := &App{}
	p := newLoopPoller()
	var frames atomic.Int32
	a.handle(1, func(backend.RawEvent) {}, func() bool {
		frames.Add(1)
		return false
	})
	done := runLoop(a, p)
	p.Wake()
	deadline := time.Now().Add(5 * time.Second)
	for frames.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	a.Quit()
	waitDone(t, done, "the loop to stop")
	if frames.Load() == 0 {
		t.Fatal("the loop never stepped a frame")
	}
}

func TestAppQuitsItself(t *testing.T) {
	closeReq := func(f *runFakeApp) backend.Event {
		return backend.Event{Window: f.windowID(0), Raw: &backend.RawCloseRequestEvent{}}
	}
	tests := []struct {
		name     string
		cfg      WindowConfig
		tray     bool
		event    func(f *runFakeApp) backend.Event
		wantQuit bool
	}{
		{"last window closes", WindowConfig{}, false, closeReq, true},
		{"CloseHide keeps the app", WindowConfig{CloseAction: CloseHide}, false, closeReq, false},
		{"ClosePrevent keeps the app", WindowConfig{CloseAction: ClosePrevent}, false, closeReq, false},
		{"a tray keeps the app", WindowConfig{}, true, closeReq, false},
		{"quit request", WindowConfig{CloseAction: ClosePrevent}, false,
			func(*runFakeApp) backend.Event {
				return backend.Event{Raw: &backend.RawQuitRequestEvent{}}
			}, true},
		{"display lost", WindowConfig{CloseAction: ClosePrevent}, false,
			func(*runFakeApp) backend.Event {
				return backend.Event{Raw: &backend.RawDisplayLostEvent{}}
			}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &runFakeApp{
				tray:    tray.NewMemoryTray(),
				wake:    make(chan struct{}, 1),
				started: make(chan struct{}),
			}
			app, err := NewAppOnBackend(AppConfig{}, &host.Backend{App: fake})
			if err != nil {
				t.Fatal(err)
			}
			app.AddWindow(tc.cfg)
			if tc.tray {
				app.AddTray(TrayConfig{Title: "T"})
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- app.Run(ctx) }()
			<-fake.started
			fake.inject(tc.event(fake))
			wait := 300 * time.Millisecond
			if tc.wantQuit {
				wait = 5 * time.Second
			}
			select {
			case err := <-done:
				if !tc.wantQuit {
					t.Fatalf("app quit (%v), want it alive", err)
				}
				if err != nil {
					t.Fatalf("Run() = %v, want nil", err)
				}
			case <-time.After(wait):
				if tc.wantQuit {
					t.Fatal("app did not quit")
				}
				cancel()
				<-done
			}
		})
	}
}

func TestRunEndsOnQuitAndOnContextCancel(t *testing.T) {
	tests := []struct {
		name string
		end  func(a *App, cancel context.CancelFunc)
	}{
		{"Quit", func(a *App, _ context.CancelFunc) { a.Quit() }},
		{"context cancel", func(_ *App, cancel context.CancelFunc) { cancel() }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &runFakeApp{wake: make(chan struct{}, 1), started: make(chan struct{})}
			app, err := NewAppOnBackend(AppConfig{}, &host.Backend{App: fake})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- app.Run(ctx) }()
			select {
			case <-fake.started:
			case <-time.After(5 * time.Second):
				t.Fatal("the loop did not start")
			}
			tc.end(app, cancel)
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("Run() = %v, want nil", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Run did not return")
			}
		})
	}
}
