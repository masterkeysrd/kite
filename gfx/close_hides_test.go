package gfx_test

import (
	"context"
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

// TestCloseActions verifies the close request raised through the caption close
// path (engine.CloseWindow -> wired OnClose) follows the window's CloseAction:
// from the creation config or from OnCloseRequested, which takes precedence.
func TestCloseActions(t *testing.T) {
	tests := []struct {
		name        string
		cfg         gfx.CloseAction
		handler     func() gfx.CloseAction
		wantClosed  bool
		wantVisible bool
	}{
		{"config allow closes", gfx.CloseAllow, nil, true, true},
		{"config hide hides", gfx.CloseHide, nil, false, false},
		{"config prevent keeps open", gfx.ClosePrevent, nil, false, true},
		{
			"handler overrides config",
			gfx.CloseHide,
			func() gfx.CloseAction { return gfx.ClosePrevent },
			false,
			true,
		},
		{
			"handler allows over config prevent",
			gfx.ClosePrevent,
			func() gfx.CloseAction { return gfx.CloseAllow },
			true,
			true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pApp := newMockPlatformApp()
			app := newMockApp(t, gfx.AppConfig{}, pApp)
			win := app.AddWindow(gfx.WindowConfig{
				Title:       "Close",
				Width:       400,
				Height:      300,
				CloseAction: tc.cfg,
			})
			if tc.handler != nil {
				win.OnCloseRequested(tc.handler)
			}

			done := make(chan error, 1)
			go func() {
				done <- app.Run(context.Background())
			}()
			waitUntil(t, func() bool {
				pApp.mu.Lock()
				defer pApp.mu.Unlock()
				return len(pApp.windows) == 1
			}, "window to open")

			pApp.post(func() {
				engine.CloseWindow(win.Engine())
			})

			waitUntil(t, func() bool {
				pApp.mu.Lock()
				defer pApp.mu.Unlock()
				w := pApp.windows[0]
				return w.closed.Load() == tc.wantClosed && w.Visible() == tc.wantVisible
			}, "window to settle after the close request")

			if tc.wantClosed == false && win.Engine().IsClosed() {
				t.Error("engine closed although the close request was refused")
			}

			app.Quit()
			if err := <-done; err != nil {
				t.Fatalf("App.Run error: %v", err)
			}
		})
	}
}
