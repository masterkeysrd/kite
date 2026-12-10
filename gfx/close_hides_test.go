package gfx_test

import (
	"context"
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

// TestCloseHidesAppKeepsWindowAlive verifies a SetCloseHides(true) window
// invoked through the caption close path (engine.CloseWindow -> wired
// OnClose) hides instead of closing, keeping the app and engine alive.
func TestCloseHidesAppKeepsWindowAlive(t *testing.T) {
	pApp := newMockPlatformApp()
	app := gfxtest.NewApp(gfx.AppConfig{}, gfxtest.AppBackends{Platform: pApp})

	win := app.AddWindow(gfx.WindowConfig{
		Title:  "CloseHides",
		Width:  400,
		Height: 300,
	})
	win.SetCloseHides(true)

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()

	waitUntil(t, func() bool {
		pApp.mu.Lock()
		defer pApp.mu.Unlock()
		return len(pApp.windows) == 1
	}, "close-hides window to open")

	pApp.post(func() {
		engine.CloseWindow(win.Engine())
	})

	waitUntil(t, func() bool {
		pApp.mu.Lock()
		defer pApp.mu.Unlock()
		return len(pApp.windows) == 1 && !pApp.windows[0].Visible()
	}, "window hidden by close-hides path")

	pApp.mu.Lock()
	closed := pApp.windows[0].closed.Load()
	pApp.mu.Unlock()
	if closed {
		t.Fatal("expected window NOT to close when close-hides intercepts the close request")
	}
	if win.Engine().IsClosed() {
		t.Fatal("expected engine to stay alive when close-hides intercepts")
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("App.Run error: %v", err)
	}
}
