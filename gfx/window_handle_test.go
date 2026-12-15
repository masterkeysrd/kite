package gfx_test

import (
	"context"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
)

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
			pApp := newMockPlatformApp()
			app := newMockApp(t, gfx.AppConfig{}, pApp)
			win := app.TestWindow(gfx.WindowConfig{
				Title:       "Close",
				Width:       400,
				Height:      300,
				CloseAction: tc.cfg,
			})

			handled := make(chan struct{}, 1)
			win.OnCloseRequested(func(ev event.Event) {
				if req, ok := ev.(*event.CloseRequestEvent); ok && req.Reason == event.CloseReasonUser {
					if tc.handler != nil {
						tc.handler(ev)
					}
					handled <- struct{}{}
				}
			})

			done := make(chan error, 1)
			go func() {
				done <- app.Run(context.Background())
			}()
			waitUntil(t, func() bool {
				pApp.mu.Lock()
				defer pApp.mu.Unlock()
				return len(pApp.windows) == 1 && pApp.windows[0].Visible()
			}, "window to open")

			pApp.post(win.RequestClose)
			<-handled
			if !tc.wantClosed {
				alive := make(chan struct{})
				win.Post(func() { close(alive) })
				<-alive
			}

			waitUntil(t, func() bool {
				pApp.mu.Lock()
				defer pApp.mu.Unlock()
				w := pApp.windows[0]
				return w.closed.Load() == tc.wantClosed && w.Visible() == tc.wantVisible
			}, "window to settle after the close request")

			if tc.wantClosed == false && testHost(win).IsClosed() {
				t.Error("engine closed although the close request was refused")
			}

			app.Quit()
			if err := <-done; err != nil {
				t.Fatalf("App.Run error: %v", err)
			}
		})
	}
}
