package gfx_test

import (
	"context"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func runApp(t *testing.T, app *gfx.App) func() error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	return func() error {
		t.Helper()
		app.Quit()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not return after Quit")
			return nil
		}
	}
}

func waitOpened(t *testing.T, fp *gfxtest.FakePlatform) *gfxtest.FakeWindow {
	t.Helper()
	select {
	case w := <-fp.Opened():
		return w
	case <-time.After(5 * time.Second):
		t.Fatal("surface did not open on the fake platform")
		return nil
	}
}

func warningsFor(app *gfx.App, field string) []string {
	var out []string
	for _, w := range app.ResolvedConfig().Warnings {
		if w.Field == field {
			out = append(out, w.Message)
		}
	}
	return out
}

func eventually(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func testWindow(a *gfx.App, cfg gfx.WindowConfig) *gfx.WindowHandle {
	w := a.CreateWindow(cfg)
	a.OnStart(func(ctx context.Context) error {
		_, err := w.Open().Await(ctx)
		return err
	})
	return w
}

func waitCapsKnown(t *testing.T, win gfx.Window) {
	t.Helper()
	eventually(t, func() bool { return win.Capabilities() != 0 }, "known capabilities")
}

// liveFixture runs an app with one window and one panel on a fake platform
// that has no backdrop and no native opacity support.
func liveFixture(t *testing.T) (*gfx.App, *gfx.WindowHandle, *gfx.PanelHandle) {
	t.Helper()
	fp := gfxtest.NewFakePlatform()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.CreateWindow(gfx.WindowConfig{})
	panel := app.CreatePanel(gfx.PanelConfig{Hidden: true})
	openOnStart(app, win, panel)
	stop := runApp(t, app)
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	waitOpened(t, fp)
	waitOpened(t, fp)
	select {
	case <-fp.Running():
	case <-time.After(5 * time.Second):
		t.Fatal("app did not reach its event loop")
	}
	waitCapsKnown(t, win)
	waitCapsKnown(t, panel)
	return app, win, panel
}
