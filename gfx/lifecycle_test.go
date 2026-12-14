package gfx

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/shell/popup"
)

type lifecycleBackend struct {
	*runFakeApp
	traits     backend.Traits
	beforePoll func()
}

var _ backend.Backend = (*lifecycleBackend)(nil)

func (b *lifecycleBackend) Traits() backend.Traits { return b.traits }

func (b *lifecycleBackend) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	if b.beforePoll != nil {
		b.beforePoll()
	}
	return b.runFakeApp.PollEvents(until, buf)
}

func TestQuitSources(t *testing.T) {
	for _, tc := range []struct {
		name         string
		votes, hooks int32
	}{
		{"window handler", 1, 1},
		{"OS", 1, 1},
		{"policy", 0, 1},
		{"context", 0, 0},
		{"display lost", 0, 0},
		{"start error", 0, 0},
		{"tray", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &lifecycleBackend{runFakeApp: newRunFakeApp()}
			a, err := New(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var votes, hooks, stops, closes atomic.Int32
			var started context.Context
			var startErr error
			w := a.AddWindow(WindowConfig{})
			doc := w.Engine().Document()
			doc.AddEventListener(event.EventCloseRequest, func(e event.Event) {
				ev, ok := e.(*event.CloseRequestEvent)
				if !ok || ev.Reason != event.CloseReasonQuit {
					t.Errorf("unexpected vote: %v", e)
				}
				votes.Add(1)
			})
			doc.AddEventListener(event.EventClose, func(event.Event) {
				if tc.name != "policy" && stops.Load() != 1 {
					t.Error("close before OnStop")
				}
				closes.Add(1)
			})
			if tc.name == "tray" {
				a.AddTray(TrayConfig{}).OnClick(func(tray.ClickEvent) { a.Quit() })
			}
			a.OnStart(func(c context.Context) error {
				started = c
				switch tc.name {
				case "window handler":
					w.Engine().PostMacro(a.Quit)
				case "OS":
					b.inject(&backend.RawQuitRequestEvent{})
				case "policy":
					b.post(0, &backend.RawCloseRequestEvent{})
				case "context":
					cancel()
				case "display lost":
					b.inject(&backend.RawDisplayLostEvent{})
				case "start error":
					startErr = errors.New("startup")
				case "tray":
					b.tray.Click(tray.ClickEvent{Button: tray.ButtonLeft})
				}
				return startErr
			})
			a.OnQuitRequested(func() QuitAction {
				if votes.Load() != tc.votes {
					t.Error("app voted before windows")
				}
				hooks.Add(1)
				return QuitRefuse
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
			if err := a.Run(ctx); !errors.Is(err, startErr) {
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
			b := &lifecycleBackend{runFakeApp: newRunFakeApp()}
			a, err := New(b, AppConfig{QuitDeadline: tc.deadline})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var refused atomic.Bool
			var hooks atomic.Int32
			for i := range 2 {
				eng := a.AddWindow(WindowConfig{}).Engine()
				eng.Document().AddEventListener(event.EventCloseRequest, func(e event.Event) {
					if i == 1 && tc.name == "one refusal" {
						e.PreventDefault()
						refused.Store(true)
					}
				})
				if i == 1 && tc.name == "silent" {
					eng.PostMacro(func() {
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
			a.OnQuitRequested(func() QuitAction {
				hooks.Add(1)
				return QuitAllow
			})
			a.OnStop(cancel)
			if tc.name != "silent" {
				a.Quit()
			}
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
			b := &lifecycleBackend{runFakeApp: newRunFakeApp()}
			b.traits = backend.Traits{StayAfterLastWindow: tc.stay, QuitDeadline: time.Minute}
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
			b := newRunFakeApp()
			a, err := New(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			eng := host.New(host.Options{Width: 50, Height: 50, Hidden: true})
			answers := 0
			open := func() {
				a.openPopupWindow(popup.OpenRequest{
					Engine: eng,
					Ready: func(win backend.Window, err error) {
						answers++
						if win != nil || err == nil {
							t.Errorf("open during Stop: %v, %v", win, err)
						}
						eng.Close()
					},
				})
			}
			if source == "stop hook" {
				a.OnStop(open)
				a.Quit()
			} else {
				a.OnStart(func(context.Context) error {
					open()
					if source == "context" {
						cancel()
					} else {
						b.inject(&backend.RawDisplayLostEvent{})
					}
					return nil
				})
			}
			if err := a.Run(ctx); err != nil || answers != 1 || len(b.opts) != 0 {
				t.Errorf("Run = %v, answers %d, created %d", err, answers, len(b.opts))
			}
		})
	}
}

func TestActionSnapshot(t *testing.T) {
	for _, name := range []string{"action", "after poll"} {
		t.Run(name, func(t *testing.T) {
			a, p := &App{}, newLoopPoller()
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
