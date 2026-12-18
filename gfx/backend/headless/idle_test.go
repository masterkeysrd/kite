package headless_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
)

func startWindow(t *testing.T, cfg headless.DriverConfig) (headless.Driver, *gfx.WindowHandle) {
	t.Helper()
	d := headless.NewDriver(cfg)
	b := headless.New(headless.Config{Driver: d, GPU: headless.GPURecord, KeepLast: true})
	app, err := gfx.New(b, gfx.AppConfig{Fonts: gfx.NewFontRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	app.ObserveLoops(d.Observer(nil))
	win := app.CreateWindow(gfx.WindowConfig{Width: 80, Height: 60})
	app.OnStart(func(ctx context.Context) error {
		_, err := win.Open().Await(ctx)

		return err
	})
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context()) }()
	t.Cleanup(func() {
		app.Quit()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(2 * time.Second):
			t.Error("app failed to stop")
		}
	})
	select {
	case <-d.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("window did not open")
	}
	if cfg.ManualTicks {
		synctest.Wait()
		d.Tick()
	}
	if err := d.Settle(); err != nil {
		t.Fatal(err)
	}

	return d, win
}

func TestBusyDocument(t *testing.T) {
	d, win := startWindow(t, headless.DriverConfig{})
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	win.Post(func() {
		close(started)
		for {
			select {
			case <-release:
				return
			default:
				runtime.Gosched()
			}
		}
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("task did not start")
	}
	err := d.WaitForIdle(time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "window ") ||
		!strings.Contains(err.Error(), "macrotask") {
		t.Fatalf("expected document and task, got %v", err)
	}
}

func TestManualDisplayClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		d, win := startWindow(t, headless.DriverConfig{Start: start, ManualTicks: true})
		frame := make(chan time.Time, 1)
		win.RequestAnimationFrame(func(now time.Time) { frame <- now })
		time.AfterFunc(time.Second, func() {
			d.Advance(time.Second)
			d.Tick()
		})
		select {
		case now := <-frame:
			if !now.Equal(start.Add(time.Second)) {
				t.Fatalf("unexpected animation time: %v", now)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("animation stalled")
		}
		w := d.Windows()[0]
		w.SetCaps(backend.CapAppMenu)
		synctest.Wait()
		d.Tick()
		if err := d.Settle(); err != nil {
			t.Fatal(err)
		}
		if !w.Capabilities().Has(backend.CapAppMenu) || w.LastList() == nil {
			t.Fatal("missing simulated capabilities or recording")
		}
	})
}
