package gfxtest_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/internal/dom"
)

func TestWaitForIdle(t *testing.T) {
	fp := gfxtest.NewDriver()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.CreateWindow(gfx.WindowConfig{Title: "Main"})
	panel := app.CreatePanel(gfx.PanelConfig{Width: 100, Height: 80})
	app.OnStart(func(ctx context.Context) error {
		if _, err := win.Open().Await(ctx); err != nil {
			return err
		}
		_, err := panel.Open().Await(ctx)
		return err
	})
	stop := runApp(t, app)
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Error(err)
		}
	})
	waitOpened(t, fp)
	waitOpened(t, fp)
	fp.WaitForIdle()
	var calls atomic.Int32
	win.Post(func() {
		panel.Post(func() {
			win.Post(func() {
				queue := dom.LoopFor(win.Document()).Scheduler()
				queue.QueueMicrotask(func() { calls.Add(1) })
			})
		})
	})
	fp.WaitForIdle()
	if got := calls.Load(); got != 1 {
		t.Errorf("calls = %d, want 1", got)
	}
}
