package gfx

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestHandleAppEventsRecordsTraySupport(t *testing.T) {
	a := &App{}
	a.handleAppEvents([]backend.RawEvent{&backend.RawTraySupportEvent{Supported: true}})
	if !a.traySupported.Load() {
		t.Fatal("tray support = false after a Supported event")
	}
	a.handleAppEvents([]backend.RawEvent{&backend.RawTraySupportEvent{Supported: false}})
	if a.traySupported.Load() {
		t.Fatal("tray support = true after an unsupported event")
	}
}

func TestHandleAppEventsQuits(t *testing.T) {
	tests := []struct {
		name string
		ev   backend.RawEvent
		want bool
	}{
		{"quit request", &backend.RawQuitRequestEvent{}, true},
		{"display lost", &backend.RawDisplayLostEvent{}, true},
		{"tray support", &backend.RawTraySupportEvent{Supported: true}, false},
		{"a window event", &backend.RawFocusInEvent{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{}
			a.handleAppEvents([]backend.RawEvent{tc.ev})
			if got := a.quit.Load(); got != tc.want {
				t.Fatalf("quit = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHostInboxMergesEvents(t *testing.T) {
	move := func(x float32, btn event.MouseButton) *backend.RawMouseEvent {
		return &backend.RawMouseEvent{X: x, Move: true, Button: btn}
	}
	resize := func(w float32) *backend.RawResizeEvent { return &backend.RawResizeEvent{Width: w} }
	focus := &backend.RawFocusInEvent{}
	tests := []struct {
		name string
		in   []backend.RawEvent
		want []backend.RawEvent
	}{
		{
			"consecutive resizes",
			[]backend.RawEvent{resize(1), resize(2), resize(3)},
			[]backend.RawEvent{resize(3)},
		},
		{
			"pointer moves with the same button",
			[]backend.RawEvent{move(1, 0), move(2, 0)},
			[]backend.RawEvent{move(2, 0)},
		},
		{
			"pointer moves with different buttons",
			[]backend.RawEvent{move(1, event.ButtonLeft), move(2, 0)},
			[]backend.RawEvent{move(1, event.ButtonLeft), move(2, 0)},
		},
		{
			"a kind between two resizes keeps both",
			[]backend.RawEvent{resize(1), focus, resize(2)},
			[]backend.RawEvent{resize(1), focus, resize(2)},
		},
		{
			"a resize between two moves keeps all three",
			[]backend.RawEvent{move(1, 0), resize(1), move(2, 0)},
			[]backend.RawEvent{move(1, 0), resize(1), move(2, 0)},
		},
		{
			"a scroll is never merged",
			[]backend.RawEvent{
				&backend.RawMouseEvent{Move: true, DeltaY: 1},
				&backend.RawMouseEvent{Move: true, DeltaY: 1},
			},
			[]backend.RawEvent{
				&backend.RawMouseEvent{Move: true, DeltaY: 1},
				&backend.RawMouseEvent{Move: true, DeltaY: 1},
			},
		},
		{
			"key events are never merged",
			[]backend.RawEvent{&backend.RawKeyEvent{}, &backend.RawKeyEvent{}},
			[]backend.RawEvent{&backend.RawKeyEvent{}, &backend.RawKeyEvent{}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := newHostInbox()
			for _, ev := range tc.in {
				in.Post(ev)
			}
			got := in.take(nil)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d events, want %d", len(got), len(tc.want))
			}
			for i, want := range tc.want {
				if !sameRaw(got[i], want) {
					t.Fatalf("event %d = %+v, want %+v", i, got[i], want)
				}
			}
		})
	}
}

func TestHostInboxPostWakesAndNeverBlocks(t *testing.T) {
	in := newHostInbox()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			in.Post(&backend.RawKeyEvent{})
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Post blocked with nobody receiving")
	}
	select {
	case <-in.signal:
	default:
		t.Fatal("Post did not signal the loop")
	}
	if n := len(in.take(nil)); n != 1000 {
		t.Fatalf("took %d events, want 1000", n)
	}
	if n := len(in.take(nil)); n != 0 {
		t.Fatalf("a second take returned %d events, want 0", n)
	}
}

func TestHostInboxTakeSwapsBuffers(t *testing.T) {
	in := newHostInbox()
	in.Post(&backend.RawKeyEvent{})
	buf := make([]backend.RawEvent, 0, 8)
	got := in.take(buf)
	in.Post(&backend.RawFocusInEvent{})
	if len(got) != 1 {
		t.Fatalf("first take = %d events, want 1", len(got))
	}
	if _, ok := got[0].(*backend.RawKeyEvent); !ok {
		t.Fatalf("first take = %T, want the key event the later post must not overwrite", got[0])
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
	pending []backend.RawEvent
	polls   atomic.Int32
}

func newLoopPoller() *loopPoller { return &loopPoller{wake: make(chan struct{}, 1)} }

func (p *loopPoller) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *loopPoller) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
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
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{}
			tc.setup(a)
			got := a.deadline()
			if got.IsZero() != tc.zero {
				t.Fatalf("deadline() zero = %v, want %v", got.IsZero(), tc.zero)
			}
			if !tc.zero && !got.After(time.Now().Add(time.Hour)) {
				t.Fatalf("deadline() = %v, want an idle wait: frames are the windows' business", got)
			}
		})
	}
}

func TestLoopHandlesAppEventsInOrder(t *testing.T) {
	a := &App{}
	p := newLoopPoller()
	p.pending = []backend.RawEvent{
		&backend.RawTraySupportEvent{Supported: true},
		&backend.RawQuitRequestEvent{},
	}
	done := runLoop(a, p)
	p.Wake()
	waitDone(t, done, "the loop to stop after a quit request")
	if !a.traySupported.Load() {
		t.Fatal("the tray support event before the quit request was not handled")
	}
}

func TestAppQuitsItself(t *testing.T) {
	closeReq := func(f *runFakeApp) { f.post(0, &backend.RawCloseRequestEvent{}) }
	tests := []struct {
		name     string
		cfg      WindowConfig
		tray     bool
		event    func(f *runFakeApp)
		wantQuit bool
	}{
		{"last window closes", WindowConfig{}, false, closeReq, true},
		{"CloseHide keeps the app", WindowConfig{CloseAction: CloseHide}, false, closeReq, false},
		{"ClosePrevent keeps the app", WindowConfig{CloseAction: ClosePrevent}, false, closeReq, false},
		{"a tray keeps the app", WindowConfig{}, true, closeReq, false},
		{"quit request", WindowConfig{CloseAction: ClosePrevent}, false,
			func(f *runFakeApp) { f.inject(&backend.RawQuitRequestEvent{}) }, true},
		{"display lost", WindowConfig{CloseAction: ClosePrevent}, false,
			func(f *runFakeApp) { f.inject(&backend.RawDisplayLostEvent{}) }, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := newRunFakeApp()
			app, err := NewApp(fake, AppConfig{})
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
			tc.event(fake)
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
			fake := newRunFakeApp()
			app, err := NewApp(fake, AppConfig{})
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

func TestScheduleNeverWaitsForTheLoop(t *testing.T) {
	a := &App{}
	var ran atomic.Int32
	returned := make(chan struct{})
	go func() {
		a.schedule(func() { ran.Add(1) })
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("schedule blocked while the loop was not running")
	}
	if got := ran.Load(); got != 0 {
		t.Fatalf("scheduled work ran %d times before the loop ran it", got)
	}
	a.runScheduled()
	if got := ran.Load(); got != 1 {
		t.Fatalf("scheduled work ran %d times, want 1", got)
	}
}
