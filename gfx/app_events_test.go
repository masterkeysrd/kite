package gfx

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

func TestHandleAppEventsRecordsTraySupport(t *testing.T) {
	a := &App{listeners: new(internaldom.Target)}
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
		{"a window event", &backend.RawFocusEvent{Focused: true}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{listeners: new(internaldom.Target)}
			a.handleAppEvents([]backend.RawEvent{tc.ev})
			if got := a.quit.Load(); got != tc.want {
				t.Fatalf("quit = %v, want %v", got, tc.want)
			}
		})
	}
}

type quitProbe struct {
	*runtime.Window
	requests int
	reason   event.CloseReason
}

var _ dom.DefaultActionHandler = (*quitProbe)(nil)

func (p *quitProbe) HandleDefaultAction(ev event.Event) {
	if request, ok := ev.(*event.CloseRequestEvent); ok && request.Target() == p {
		p.requests++
		p.reason = request.Reason
	}
}

func TestQuitAsksHostsWithoutListeners(t *testing.T) {
	for _, name := range []string{"empty", "cancelled", "once fired"} {
		t.Run(name, func(t *testing.T) {
			eng := runtime.NewForHandle(runtime.Options{
				Width:  20,
				Height: 20,
			})
			t.Cleanup(eng.Close)

			probe := &quitProbe{Window: eng}
			runtime.BindHost(eng, probe)
			w := &windowEvents{eng: eng}
			a := &App{
				listeners: new(internaldom.Target),
				cfg:       AppConfig{QuitDeadline: time.Hour},
				hosts:     []*windowEvents{w},
			}
			a.AddEventListener(event.EventQuitRequest, func(event.Event) {})
			fn := func(ev event.Event) {
				ev.PreventDefault()
			}

			switch name {
			case "cancelled":
				probe.AddEventListener(event.EventCloseRequest, fn).Cancel()
			case "once fired":
				probe.AddEventListener(event.EventCloseRequest, fn, event.Once())
				if runtime.RequestQuit(eng) {
					t.Fatal("once listener did not refuse the first request")
				}
			}

			a.Quit()
			a.advance()
			vote := a.life.vote
			if a.life.phase != askingWindows || vote == nil || len(vote.waiting) != 1 {
				t.Fatal("quit skipped the listener-free host")
			}
			if err := runtime.Loop(eng).Frame(nil); err != nil {
				t.Fatal(err)
			}
			if probe.requests != 1 || probe.reason != event.CloseReasonQuit {
				t.Fatalf("requests = %d, reason = %v", probe.requests, probe.reason)
			}

			a.runScheduled()
			a.advance()
			if a.life.phase != askingApp || a.life.vote != nil {
				t.Errorf("host did not allow on dispatch: phase %d", a.life.phase)
			}
		})
	}
}

func TestWindowEventsFrameSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name    string
		frame   backend.RawWindowStateEvent
		changed Changed
	}{
		{"minimized", backend.RawWindowStateEvent{State: DisplayStateMinimized},
			ChangedDisplay | ChangedVisible},
		{"maximized", backend.RawWindowStateEvent{State: DisplayStateMaximized}, ChangedDisplay},
		{"fullscreen", backend.RawWindowStateEvent{State: DisplayStateFullscreen}, ChangedDisplay},
		{"normal", backend.RawWindowStateEvent{State: DisplayStateNormal}, ChangedDisplay},
		{"unknown", backend.RawWindowStateEvent{State: DisplayStateUnknown}, ChangedDisplay},
		{"moved", backend.RawWindowStateEvent{
			Position: Point{X: 50, Y: 7}, PositionKnown: true,
		}, ChangedPosition},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := runtime.New(runtime.Options{Width: 20, Height: 20})
			t.Cleanup(eng.Close)
			s := surfaceOf(eng.Document())
			if s == nil {
				t.Fatal("missing surface")
			}
			d := windowEvents{eng: eng, s: s}
			if tc.name == "unknown" {
				d.handle(&backend.RawWindowStateEvent{State: DisplayStateNormal})
			}
			var count int
			runtime.Target(eng).AddEventListener(event.EventStateChange, func(ev event.Event) {
				count++
				change, ok := ev.(*WindowStateEvent)
				if !ok || change.Changed != tc.changed || change.State != s.State() {
					t.Errorf("state event = %+v, want changed mask %v", ev, tc.changed)
				}
			})
			d.handle(&tc.frame)
			d.handle(&tc.frame)
			got := s.State()
			state := tc.frame.State
			minimized := state == backend.DisplayStateMinimized
			if count != 1 || got.Visible == minimized || got.Display != state ||
				got.Position != tc.frame.Position || got.PositionKnown != tc.frame.PositionKnown {
				t.Errorf("got %d changes, state %+v, want one for %+v", count, got, tc.frame)
			}
		})
	}
}

func TestHostInboxMergesEvents(t *testing.T) {
	move := func(x float32, btn mouse.Button) *backend.RawMouseEvent {
		return &backend.RawMouseEvent{X: x, Action: mouse.ActionMove, Button: btn}
	}
	resize := func(w float32) *backend.RawResizeEvent { return &backend.RawResizeEvent{Width: w} }
	focus := &backend.RawFocusEvent{Focused: true}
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
			[]backend.RawEvent{move(1, mouse.ButtonLeft), move(2, 0)},
			[]backend.RawEvent{move(1, mouse.ButtonLeft), move(2, 0)},
		},
		{
			"focus precedes the merged resize",
			[]backend.RawEvent{resize(1), focus, resize(2)},
			[]backend.RawEvent{focus, resize(2)},
		},
		{
			"moves merge across resize",
			[]backend.RawEvent{move(1, 0), resize(1), move(2, 0)},
			[]backend.RawEvent{move(2, 0), resize(1)},
		},
		{
			"wheel samples retain both deltas",
			[]backend.RawEvent{
				&backend.RawMouseEvent{Action: mouse.ActionWheel, DeltaY: 1},
				&backend.RawMouseEvent{Action: mouse.ActionWheel, DeltaY: 1},
			},
			[]backend.RawEvent{&backend.RawMouseEvent{Action: mouse.ActionWheel, DeltaY: 2}},
		},
		{
			"opposing wheel samples remain wheel input",
			[]backend.RawEvent{
				&backend.RawMouseEvent{Action: mouse.ActionWheel, DeltaY: 1},
				&backend.RawMouseEvent{Action: mouse.ActionWheel, DeltaY: -1},
			},
			[]backend.RawEvent{&backend.RawMouseEvent{Action: mouse.ActionWheel}},
		},
		{
			"key events are never merged",
			[]backend.RawEvent{&backend.RawKeyEvent{}, &backend.RawKeyEvent{}},
			[]backend.RawEvent{&backend.RawKeyEvent{}, &backend.RawKeyEvent{}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			win := runtime.New(runtime.Options{Width: 20, Height: 20})
			t.Cleanup(win.Close)
			in := runtime.Loop(win)
			var got []backend.RawEvent
			var samples []backend.RawEvent
			runtime.SetSessionInput(win, func(raw backend.RawEvent) {
				got = append(got, raw)
				if batch := in.Coalesced(); len(batch) > 0 {
					samples = append(samples, batch...)
				} else {
					samples = append(samples, raw)
				}
			})
			for _, ev := range tc.in {
				in.Post(ev)
			}
			for range tc.in {
				if err := in.Frame(nil); err != nil {
					t.Fatal(err)
				}
			}
			if len(samples) != len(tc.in) {
				t.Fatalf("samples = %v, want %v", samples, tc.in)
			}
			for _, raw := range tc.in {
				if !slices.Contains(samples, raw) {
					t.Errorf("missing sample %+v", raw)
				}
			}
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
	case *backend.RawFocusEvent:
		y, ok := b.(*backend.RawFocusEvent)

		return ok && x.Focused == y.Focused
	}
	return false
}

type loopPoller struct {
	backend.NoCapture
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

func (*loopPoller) WindowsClosed() bool { return true }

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
	a := &App{listeners: new(internaldom.Target)}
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
	drained := make(chan struct{})
	a.schedule(func() { close(drained) })
	waitDone(t, drained, "scheduled actions")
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
			a := &App{listeners: new(internaldom.Target)}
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
	a := &App{listeners: new(internaldom.Target)}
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

func TestWindowFailureScope(t *testing.T) {
	cause := errors.New("draw failed")
	for _, tc := range []struct {
		name string
		raw  backend.RawEvent
		want error
	}{
		{"surface", &backend.WindowError{Err: cause}, nil},
		{"device", &backend.BackendError{Err: cause}, cause},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newLifecycleBackend(backend.Traits{})
			a, err := New(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			first := a.CreateWindow(WindowConfig{CloseAction: ClosePrevent})
			other := a.CreateWindow(WindowConfig{})
			var reports, closes, responses atomic.Int32
			first.AddEventListener(event.EventClose, func(event.Event) {
				closes.Add(1)
			})
			a.OnError(func(w Window, err error) {
				var local *backend.WindowError
				if w != first || !errors.Is(err, cause) || !errors.As(err, &local) {
					t.Errorf("unexpected report: %v, %v", w, err)
				}
				reports.Add(1)
				other.Post(func() {
					responses.Add(1)
					other.Close()
				})
			})
			a.OnStart(func(ctx context.Context) error {
				for _, w := range []*WindowHandle{first, other} {
					if _, err := w.Open().Await(ctx); err != nil {
						return err
					}
				}
				b.driver.Windows()[0].Inject(tc.raw)
				return nil
			})
			err = a.Run(t.Context())
			if !errors.Is(err, tc.want) || closes.Load() != 1 {
				t.Fatalf("Run = %v, closes = %d", err, closes.Load())
			}
			want := int32(1)
			if tc.want != nil {
				want = 0
			}
			if reports.Load() != want || responses.Load() != want {
				t.Errorf("reports = %d, responses = %d", reports.Load(), responses.Load())
			}
		})
	}
}

type orderedCancelContext struct {
	context.Context
	propagating atomic.Bool
	release     chan struct{}
	after       func()
}

var _ context.Context = (*orderedCancelContext)(nil)

func (*orderedCancelContext) Value(any) any { return nil }

func (c *orderedCancelContext) Err() error {
	err := c.Context.Err()
	if err != nil && c.propagating.CompareAndSwap(false, true) {
		<-c.release
	}
	return err
}

func (c *orderedCancelContext) AfterFunc(fn func()) func() bool {
	c.after = fn
	return func() bool { return false }
}

func TestIdleTrayCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := headless.NewDriver(headless.DriverConfig{})
		fake := headless.New(headless.Config{Driver: d})
		app, err := New(fake, AppConfig{})
		if err != nil {
			t.Fatal(err)
		}
		app.CreateTray(TrayConfig{Title: "T"})
		parent, cancel := context.WithCancel(t.Context())
		ctx := &orderedCancelContext{Context: parent, release: make(chan struct{})}
		done := make(chan error, 1)
		go func() { done <- app.Run(ctx) }()
		<-d.Running()
		synctest.Wait()
		cancel()
		synctest.Wait()
		if ctx.after != nil {
			go ctx.after()
			synctest.Wait()
		}
		close(ctx.release)
		synctest.Wait()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		default:
			fake.Wake()
			t.Fatal("Run stayed in PollEvents after tray app cancellation")
		}
	})
}

func TestAppQuitsItself(t *testing.T) {
	closeReq := func(f headless.Driver) { f.Windows()[0].Inject(&backend.RawCloseRequestEvent{}) }
	tests := []struct {
		name     string
		cfg      WindowConfig
		tray     bool
		event    func(f headless.Driver)
		wantQuit bool
	}{
		{"last window closes", WindowConfig{}, false, closeReq, true},
		{"CloseHide keeps the app", WindowConfig{CloseAction: CloseHide}, false, closeReq, false},
		{"ClosePrevent keeps the app", WindowConfig{CloseAction: ClosePrevent}, false, closeReq, false},
		{"a tray keeps the app", WindowConfig{}, true, closeReq, false},
		{"quit request", WindowConfig{CloseAction: ClosePrevent}, false,
			func(f headless.Driver) { f.Inject(&backend.RawQuitRequestEvent{}) }, true},
		{"display lost", WindowConfig{CloseAction: ClosePrevent}, false,
			func(f headless.Driver) { f.Inject(&backend.RawDisplayLostEvent{}) }, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := headless.NewDriver(headless.DriverConfig{})
			fake := headless.New(headless.Config{Driver: d})
			app, err := New(fake, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			loaded := make(chan struct{})
			w := app.TestWindow(tc.cfg)
			w.Post(func() { close(loaded) })
			if tc.tray {
				app.CreateTray(TrayConfig{Title: "T"})
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- app.Run(ctx) }()
			<-loaded
			tc.event(d)
			wait := 300 * time.Millisecond
			if tc.wantQuit {
				wait = 5 * time.Second
			}
			select {
			case err := <-done:
				if !tc.wantQuit {
					t.Fatalf("app quit (%v), want it alive", err)
				}
				var want error
				if tc.name == "display lost" {
					want = errDisplayLost
				}
				if !errors.Is(err, want) {
					t.Fatalf("Run() = %v, want %v", err, want)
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
			d := headless.NewDriver(headless.DriverConfig{})
			fake := headless.New(headless.Config{Driver: d})
			app, err := New(fake, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- app.Run(ctx) }()
			select {
			case <-d.Running():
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
	a := &App{listeners: new(internaldom.Target)}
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

func TestDocumentHasFocusFollowsWindow(t *testing.T) {
	app, err := New(headless.New(headless.Config{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	win := app.CreateWindow(WindowConfig{})
	t.Cleanup(win.Destroy)
	panel := app.CreatePanel(PanelConfig{})
	t.Cleanup(panel.Destroy)
	popup := app.CreatePopup(win, PopupConfig{})
	t.Cleanup(popup.Destroy)

	for _, tc := range []struct {
		name string
		host *surface
	}{
		{name: "window", host: win.surface},
		{name: "panel", host: panel.surface},
		{name: "popup", host: popup.surface},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := tc.host.Document()
			if doc.HasFocus() {
				t.Fatal("unfocused surface reported focus")
			}
			eng := tc.host.host
			activate := &backend.RawFocusEvent{Focused: true}
			runtime.DispatchWindow(eng, activate)
			if !doc.HasFocus() {
				t.Error("document missed activation")
			}
			runtime.NotifyClose(eng)
			if doc.HasFocus() {
				t.Error("document retained focus after close")
			}
			runtime.DispatchWindow(eng, activate)
			if !doc.HasFocus() {
				t.Error("document missed reactivation")
			}
			runtime.DispatchWindow(eng, &backend.RawFocusEvent{Focused: false})
			if doc.HasFocus() {
				t.Error("document retained focus after blur")
			}
		})
	}
}

func TestExplicitDispatch(t *testing.T) {
	app, err := New(newLifecycleBackend(backend.Traits{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	win := app.CreateWindow(WindowConfig{})
	t.Cleanup(win.Destroy)

	for _, target := range []event.EventTarget{win.Body(), win, app} {
		var cancel event.Subscription
		calls := 0
		target.AddEventListener("probe", func(e event.Event) {
			calls++
			if e.Target() != target || e.CurrentTarget() != target {
				t.Errorf("wrong target on %T", target)
			}
			cancel.Cancel()
			e.PreventDefault()
		}, event.Once())
		cancel = target.AddEventListener("probe", func(event.Event) {
			t.Errorf("cancelled listener ran on %T", target)
		})

		if target.DispatchEvent(event.New("probe", event.Init{Cancelable: true})) {
			t.Errorf("%T accepted prevented event", target)
		}
		if !target.DispatchEvent(event.New("probe", event.Init{Cancelable: true})) || calls != 1 {
			t.Errorf("%T once listener ran %d times", target, calls)
		}
	}
}

func TestEventTaskContext(t *testing.T) {
	app, err := New(newLifecycleBackend(backend.Traits{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	win := app.CreateWindow(WindowConfig{})
	t.Cleanup(win.Destroy)
	body := win.Body()
	var order string
	body.AddEventListener("probe", func(e event.Event) {
		p, resolve := promise.Deferred[string](e.Context())
		p.Then(func(value string) { order += value }, nil)
		resolve("b", nil)
		if _, err := p.Await(e.Context()); err != promise.ErrAwaitOnLoop {
			t.Errorf("Await = %v", err)
		}
		order += "a"
	})
	body.AddEventListener("probe", func(event.Event) { order += "c" })
	body.DispatchEvent(event.New("probe", event.Init{}))
	if order != "abc" {
		t.Errorf("listener checkpoint order = %q, want abc", order)
	}
}
