package gfx

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/shell/popup"
)

type lifecycleBackend struct {
	*headless.Backend
	driver headless.Driver
	tray   *tray.MemoryTray

	beforePoll func()
}

var _ backend.Backend = (*lifecycleBackend)(nil)

func newLifecycleBackend(traits backend.Traits) *lifecycleBackend {
	d := headless.NewDriver(headless.DriverConfig{})
	m := tray.NewMemoryTray()
	d.BindTray(m)

	return &lifecycleBackend{
		Backend: headless.New(headless.Config{Driver: d, Traits: traits}),
		driver:  d,
		tray:    m,
	}
}

func (b *lifecycleBackend) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	if b.beforePoll != nil {
		b.beforePoll()
	}

	return b.Backend.PollEvents(until, buf)
}

func TestHostPath(t *testing.T) {
	for _, kind := range []event.EventType{event.EventKeyDown, event.EventClick} {
		t.Run(string(kind), func(t *testing.T) {
			app, err := New(newLifecycleBackend(backend.Traits{}), AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			win := app.CreateWindow(WindowConfig{})
			t.Cleanup(win.Destroy)
			doc, body := win.Document(), win.Body()
			var calls []event.EventTarget
			record := func(e event.Event) {
				calls = append(calls, e.CurrentTarget())
				if e.Target() != body {
					t.Errorf("target = %T, want body", e.Target())
				}
			}
			for _, target := range []event.EventTarget{app, win, doc} {
				target.AddEventListener(kind, record, event.Capture())
				target.AddEventListener(kind, record)
			}
			body.AddEventListener(kind, record)
			body.DispatchEvent(event.New(kind, event.Init{Bubbles: true}))
			want := []event.EventTarget{win, doc, body, doc, win}
			if !slices.Equal(calls, want) {
				t.Errorf("path = %v, want %v", calls, want)
			}
		})
	}
}

func TestWindowLifecycle(t *testing.T) {
	for _, mode := range []string{"default", "hidden", "prevented"} {
		t.Run(mode, func(t *testing.T) {
			b := newLifecycleBackend(backend.Traits{})
			a, err := New(b, AppConfig{QuitPolicy: QuitExplicitly})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			w := a.CreateWindow(WindowConfig{Hidden: mode == "hidden"})
			body := w.Body()
			_, before := w.Open().Await(t.Context())
			if body == nil || before == nil || w.Focused() || a.FocusedWindow() != nil {
				t.Fatal("invalid setup state")
			}
			var got []event.EventType
			log := func(e event.Event) { got = append(got, e.Type()) }
			unexpected := func(e event.Event) { t.Errorf("unexpected capture of %s", e.Type()) }

			w.AddEventListener(event.EventLoad, unexpected, event.Capture())
			w.Document().AddEventListener(event.EventReadyToShow, unexpected, event.Capture())
			w.Document().AddEventListener(event.EventLoad, func(e event.Event) {
				if len(got) > 0 && body.ID() != "updated" {
					t.Error("load ran before the queued update")
				}
				log(e)
			})
			w.AddEventListener(event.EventClose, log)
			w.AddEventListener(event.EventReadyToShow, func(e event.Event) {
				log(e)
				if mode == "prevented" {
					e.PreventDefault()
				}
				if mode != "default" {
					w.Post(func() {
						if w.State().Visible {
							t.Error("visible before Show")
						}
						w.Show()
					})
				}
			})
			votes := 0
			w.AddEventListener(event.EventCloseRequest, func(e event.Event) {
				log(e)
				votes++
				if votes == 1 {
					e.PreventDefault()
					w.Close()
				}
			})
			w.AddEventListener(event.EventVisibilityChange, func(e event.Event) {
				log(e)
				if votes == 0 {
					w.Close()
				} else {
					w.Destroy()
				}
			})
			a.OnStart(func(ctx context.Context) error {
				if _, err := w.Open().Await(ctx); err != nil {
					return err
				}
				_, err := w.Open().Await(ctx)
				return err
			})
			var update *promise.Void
			b.beforePoll = func() {
				if len(b.driver.Windows()) == 0 || w.isOpen() {
					return
				}
				if len(b.driver.Windows()) == 1 {
					if update != nil {
						return
					}
					w.Post(func() {
						if w.Body() != body {
							t.Error("close replaced the body")
						}
						body.SetID("posted")
					})
					update = w.Update(t.Context(), func() {
						if w.Body().ID() != "posted" {
							t.Error("update ran before post")
						}
						body.SetID("updated")
					})
					a.Update(ctx, func() {
						w.AddEventListener(event.EventReadyToShow, unexpected).Cancel()
						w.Open().Catch(func(err error) {
							t.Error(err)
							cancel()
						})
					})
					return
				}
				cancel()
			}
			if err := a.Run(ctx); err != nil {
				t.Fatal(err)
			}
			if update == nil {
				t.Fatal("no update queued during close")
			}
			if _, err := update.Await(t.Context()); err != nil {
				t.Fatal(err)
			}
			want := []event.EventType{
				event.EventLoad, event.EventReadyToShow, event.EventVisibilityChange,
				event.EventCloseRequest, event.EventCloseRequest, event.EventClose,
				event.EventLoad, event.EventReadyToShow,
				event.EventVisibilityChange, event.EventClose,
			}
			if !slices.Equal(got, want) || len(b.driver.Windows()) != 2 {
				t.Errorf("windows %d, events %v, want %v", len(b.driver.Windows()), got, want)
			}
			w.Destroy()
			w.Show()
			w.Hide()
			w.Close()
			w.Pause()
			w.Resume()
			w.Post(func() { t.Error("post after destroy") })
			_, openErr := w.Open().Await(t.Context())
			if w.Body() != nil || w.Document() != nil || !errors.Is(openErr, ErrDestroyed) {
				t.Error("destroyed handle retained its document or allowed Open")
			}
		})
	}
}

func TestWindowFocusAndPause(t *testing.T) {
	for _, mode := range []string{"active", "paused"} {
		t.Run(mode, func(t *testing.T) {
			b := newLifecycleBackend(backend.Traits{})
			a, err := New(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			w := a.CreateWindow(WindowConfig{})
			defer w.Destroy()
			var resumed atomic.Bool
			if mode == "paused" {
				w.Pause()
				b.beforePoll = func() {
					if !w.isOpen() {
						return
					}
					b.beforePoll = nil
					resumed.Store(true)
					w.Resume()
				}
			}
			w.Post(func() {
				if mode == "paused" && !resumed.Load() {
					t.Error("task ran before Resume")
				}
				b.driver.Windows()[0].Inject(&backend.RawFocusEvent{Focused: true})
			})
			w.AddEventListener(event.EventActivate, func(event.Event) {
				if !w.Focused() || a.FocusedWindow() != w {
					t.Error("focus missing during focus event")
				}
				b.driver.Windows()[0].Inject(&backend.RawFocusEvent{Focused: false})
			})
			w.AddEventListener(event.EventDeactivate, func(event.Event) {
				if w.Focused() || a.FocusedWindow() != nil {
					t.Error("focus retained during blur event")
				}
				cancel()
			})
			a.OnStart(func(ctx context.Context) error {
				_, err := w.Open().Await(ctx)
				return err
			})
			if err := a.Run(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOpenDuringLiveResize(t *testing.T) {
	for _, mode := range []string{"resume", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			b := newLifecycleBackend(backend.Traits{})
			a, err := New(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			w := a.CreateWindow(WindowConfig{})
			dialog := a.CreateWindow(WindowConfig{})
			a.OnStart(func(ctx context.Context) error {
				_, err := w.Open().Await(ctx)
				return err
			})
			b.beforePoll = func() {
				if !w.isOpen() {
					return
				}
				b.beforePoll = nil
				check := func(err error) {
					if (err == nil) != (mode == "resume") {
						t.Errorf("Open = %v in %s", err, mode)
					}
					cancel()
				}
				started := make(chan struct{})
				w.Post(func() {
					result := dialog.Open()
					close(started)
					result.Then(func(promise.None) { check(nil) }, check)
				})
				<-started
				if mode == "cancel" {
					cancel()
				}
			}
			if err := a.Run(ctx); err != nil {
				t.Fatal(err)
			}
			w.Destroy()
			dialog.Destroy()
		})
	}
}

func TestQuitSources(t *testing.T) {
	for _, tc := range []struct {
		name         string
		votes, hooks int32
	}{
		{"window handler", 1, 1},
		{"OS", 1, 1},
		{"policy", 1, 1},
		{"context", 0, 0},
		{"display lost", 0, 0},
		{"start error", 0, 0},
		{"tray", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newLifecycleBackend(backend.Traits{})
			a, err := New(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var votes, hooks, stops, closes atomic.Int32
			var started context.Context
			var startErr error
			w := a.CreateWindow(WindowConfig{})
			w.AddEventListener(event.EventCloseRequest, func(e event.Event) {
				ev, ok := e.(*event.CloseRequestEvent)
				want := event.CloseReasonQuit
				if tc.name == "policy" {
					want = event.CloseReasonUser
				}
				if !ok || ev.Reason != want {
					t.Errorf("unexpected vote: %v", e)
				}
				votes.Add(1)
			})
			w.AddEventListener(event.EventClose, func(event.Event) {
				if tc.name != "policy" && stops.Load() != 1 {
					t.Error("close before OnStop")
				}
				closes.Add(1)
			})
			if tc.name == "tray" {
				a.CreateTray(TrayConfig{}).OnClick(func(tray.ClickEvent) { a.Quit() })
			}
			a.OnStart(func(c context.Context) error {
				if _, err := w.Open().Await(c); err != nil {
					return err
				}
				started = c
				switch tc.name {
				case "window handler":
					w.host.PostMacro(a.Quit)
				case "OS":
					b.driver.Inject(&backend.RawQuitRequestEvent{})
				case "policy":
					b.driver.Windows()[0].Inject(&backend.RawCloseRequestEvent{})
				case "context":
					cancel()
				case "display lost":
					b.driver.Inject(&backend.RawDisplayLostEvent{})
				case "start error":
					startErr = errors.New("startup")
				case "tray":
					b.tray.Click(tray.ClickEvent{Button: event.ButtonLeft})
				}
				return startErr
			})
			a.OnQuitRequested(func(e event.Event) {
				if votes.Load() != tc.votes {
					t.Error("app voted before windows")
				}
				hooks.Add(1)
				e.PreventDefault()
			})
			b.beforePoll = func() {
				if hooks.Load() > 0 && a.life.phase == running {
					cancel()
				}
			}
			a.OnStop(func() {
				if started == nil || started.Err() == nil || tc.hooks != 0 && ctx.Err() == nil {
					t.Error("Stop without cancellation or ignored refusal")
				}
				stops.Add(1)
			})
			err = a.Run(ctx)
			if tc.name == "display lost" {
				startErr = errDisplayLost
			}
			if !errors.Is(err, startErr) {
				t.Fatalf("Run = %v, want %v", err, startErr)
			}
			if votes.Load() != tc.votes || hooks.Load() != tc.hooks ||
				stops.Load() != 1 || closes.Load() != 1 {
				t.Errorf("votes %d hooks %d stops %d closes %d",
					votes.Load(), hooks.Load(), stops.Load(), closes.Load())
			}
			if a.Run(ctx) == nil {
				t.Error("second Run succeeded")
			}
		})
	}
}

func TestWindowQuitVotes(t *testing.T) {
	for _, tc := range []struct {
		name      string
		deadline  time.Duration
		wantHooks int32
	}{
		{"one refusal", 0, 0},
		{"silent", time.Millisecond, 1},
		{"allow", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newLifecycleBackend(backend.Traits{})
			a, err := New(b, AppConfig{QuitDeadline: tc.deadline})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var refused atomic.Bool
			var hooks atomic.Int32
			var frozenAt atomic.Pointer[time.Time]
			for i := range 2 {
				eng := a.TestWindow(WindowConfig{}).host
				checkpoint := false
				target := runtime.Target(eng)
				target.AddEventListener(event.EventCloseRequest, func(event.Event) {
					eng.Scheduler().QueueMicrotask(func() { checkpoint = true })
				})
				target.AddEventListener(event.EventCloseRequest, func(e event.Event) {
					if !checkpoint {
						t.Error("missing checkpoint between host listeners")
					}
					if i == 1 && tc.name == "one refusal" {
						e.PreventDefault()
						refused.Store(true)
					}
				})
				if i == 1 && tc.name != "silent" {
					eng.PostMacro(a.Quit)
				}
				if i == 1 && tc.name == "silent" {
					eng.PostMacro(func() {
						now := time.Now()
						frozenAt.Store(&now)
						a.Quit()
						<-ctx.Done()
					})
				}
			}
			b.beforePoll = func() {
				if refused.Load() && a.life.phase == running {
					cancel()
				}
			}
			a.AddEventListener(event.EventQuitRequest, func(event.Event) {
				if tc.name == "silent" {
					start := frozenAt.Load()
					if start == nil || time.Since(*start) < tc.deadline {
						t.Error("application voted before the silent host deadline")
					}
				}
				hooks.Add(1)
			})
			a.AddEventListener(event.EventStop, func(event.Event) { cancel() })
			if err := a.Run(ctx); err != nil {
				t.Fatal(err)
			}
			if hooks.Load() != tc.wantHooks || refused.Load() != (tc.name == "one refusal") {
				t.Errorf("hooks %d, refused %v", hooks.Load(), refused.Load())
			}
		})
	}
}

func TestQuitPolicy(t *testing.T) {
	for _, tc := range []struct {
		name             string
		policy           QuitPolicy
		stay, tray, want bool
	}{
		{"desktop", QuitAuto, false, false, true},
		{"mac", QuitAuto, true, false, false},
		{"always", QuitAfterLastWindow, true, false, true},
		{"explicit", QuitExplicitly, false, false, false},
		{"tray", QuitAfterLastWindow, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newLifecycleBackend(backend.Traits{
				StayAfterLastWindow: tc.stay,
				QuitDeadline:        time.Minute,
			})

			a, err := New(b, AppConfig{QuitPolicy: tc.policy})
			if err != nil {
				t.Fatal(err)
			}
			if tc.tray {
				a.trayCount = 1
			}
			a.trackWindow(1)
			a.windowClosed(1)
			if got := a.life.lastClosed && a.quitAfterLast(); got != tc.want {
				t.Errorf("quit = %v, want %v", got, tc.want)
			}
			if a.quitTimeout() != time.Minute {
				t.Error("deadline did not follow traits")
			}
		})
	}
}

func TestStopRejectsPendingOpen(t *testing.T) {
	for _, source := range []string{"display lost", "context", "stop hook"} {
		t.Run(source, func(t *testing.T) {
			b := newLifecycleBackend(backend.Traits{})
			queued := make(chan struct{})
			if source != "stop hook" {
				b.beforePoll = func() { <-queued }
			}
			a, err := New(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			eng := runtime.NewForHandle(runtime.Options{Width: 50, Height: 50, Hidden: true})
			answers := 0
			open := func() {
				a.startPopup(popup.OpenRequest{
					Engine: eng,
					Ready: func(win backend.Window, err error) {
						answers++
						if win != nil || err == nil {
							t.Errorf("open during Stop: %v, %v", win, err)
						}
						eng.Close()
					},
				}, nil)
			}
			if source == "stop hook" {
				a.AddEventListener(event.EventStop, func(event.Event) { open() })
				a.Quit()
			} else {
				a.OnStart(func(ctx context.Context) error {
					defer close(queued)
					open()
					if source == "context" {
						cancel()
					} else {
						b.driver.Inject(&backend.RawDisplayLostEvent{})
					}
					return nil
				})
			}
			var want error
			if source == "display lost" {
				want = errDisplayLost
			}

			runErr := a.Run(ctx)
			if !errors.Is(runErr, want) || answers != 1 || len(b.driver.Windows()) != 0 {
				t.Errorf(
					"Run = %v, answers %d, created %d",
					runErr,
					answers,
					len(b.driver.Windows()),
				)
			}
		})
	}
}

func TestActionSnapshot(t *testing.T) {
	for _, name := range []string{"action", "after poll"} {
		t.Run(name, func(t *testing.T) {
			a, p := &App{listeners: new(internaldom.Target)}, newLoopPoller()
			post := a.schedule
			if name == "after poll" {
				post = a.afterNextPoll
			}
			post(func() {
				turn := p.polls.Load()
				a.schedule(func() {
					if p.polls.Load() != turn+1 {
						t.Error("nested action did not run next turn")
					}
					a.Quit()
				})
			})
			waitDone(t, runLoop(a, p), "action snapshot")
		})
	}
}
