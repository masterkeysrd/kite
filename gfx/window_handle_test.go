package gfx_test

import (
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
)

func TestWindowListenerShortcuts(t *testing.T) {
	rig := newRig(t, gfx.AppConfig{QuitPolicy: gfx.QuitExplicitly}, 0)
	win := rig.app.TestWindow(gfx.WindowConfig{Title: "initial"})
	if win.Document().Host() != win {
		t.Fatal("document host does not match the window")
	}
	if win.Document().Host().ViewportSize() != win.ViewportSize() {
		t.Fatal("document host viewport does not match the window viewport")
	}

	var ready, changes atomic.Int32
	win.OnReadyToShow(func(ev event.Event) {
		if ev.Target() != win {
			t.Error("ready event targeted a different host")
		}
		ready.Add(1)
	})

	var cancel func()
	cancel = win.OnStateChange(func(state gfx.WindowState, changed gfx.Changed) {
		if changed&gfx.ChangedTitle == 0 || state.Title == "initial" {
			return
		}
		if state.Title != "first" {
			t.Errorf("title = %q, want first", state.Title)
		}
		changes.Add(1)
		cancel()
	})

	rig.start(t, 1)
	defer rig.stop(t)
	rig.check(t, func() bool { return ready.Load() == 1 }, "one ready event")
	for _, title := range []string{"first", "second"} {
		win.SetTitle(title)
		rig.check(t, func() bool { return win.State().Title == title }, "title change")
		if changes.Load() != 1 || ready.Load() != 1 {
			t.Fatalf("ready = %d, changes = %d", ready.Load(), changes.Load())
		}
	}
}

func TestCloseActions(t *testing.T) {
	refuse := func(ev event.Event) {
		if req, ok := ev.(*event.CloseRequestEvent); ok && req.Reason == event.CloseReasonUser {
			ev.PreventDefault()
		}
	}
	tests := []struct {
		name        string
		cfg         gfx.CloseAction
		handler     event.Listener
		wantClosed  bool
		wantVisible bool
	}{
		{"config allow closes", gfx.CloseAllow, nil, true, true},
		{"config hide hides", gfx.CloseHide, nil, false, false},
		{"config prevent keeps open", gfx.ClosePrevent, nil, false, true},
		{"listener prevents hide", gfx.CloseHide, refuse, false, true},
		{"listener respects config prevent", gfx.ClosePrevent, func(event.Event) {}, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pApp := newRig(t, gfx.AppConfig{QuitPolicy: gfx.QuitExplicitly}, 0)
			app := pApp.app

			win := app.TestWindow(gfx.WindowConfig{
				Title:       "Close",
				Width:       400,
				Height:      300,
				CloseAction: tc.cfg,
			})

			var requests atomic.Int32
			handled := make(chan struct{}, 1)
			win.OnCloseRequested(func(ev event.Event) {
				req, ok := ev.(*event.CloseRequestEvent)
				if !ok || req.Reason != event.CloseReasonUser {
					return
				}

				requests.Add(1)
				if tc.handler != nil {
					tc.handler(ev)
				}
				handled <- struct{}{}
			})

			pApp.start(t, 1)
			defer pApp.stop(t)
			pApp.check(t, pApp.window(0).Visible, "window to open")
			win.RequestClose()

			<-handled
			if !tc.wantClosed {
				alive := make(chan struct{})
				win.Post(func() { close(alive) })
				<-alive
			}

			pApp.check(t, func() bool {
				w := pApp.window(0)

				return w.Closed() == tc.wantClosed && w.Visible() == tc.wantVisible
			}, "window to settle after the close request")

			if got := requests.Load(); got != 1 {
				t.Errorf("close requests = %d, want one", got)
			}
			if !tc.wantClosed && testHost(win).IsClosed() {
				t.Error("engine closed although the close request was refused")
			}
		})
	}
}
