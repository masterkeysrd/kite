package gfx_test

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

type countingDriver struct {
	renders, closes atomic.Int32
	w, h            atomic.Int32
}

var _ gfx.Driver = (*countingDriver)(nil)

func (d *countingDriver) Resize(w, h int, _ float32) error {
	d.w.Store(int32(w))
	d.h.Store(int32(h))
	return nil
}
func (*countingDriver) UploadAtlas([]gfx.AtlasUpload) error { return nil }
func (d *countingDriver) Render(*gfx.Scene) error           { d.renders.Add(1); return nil }
func (d *countingDriver) Close() error                      { d.closes.Add(1); return nil }

type fakeClipboard struct{ gfx.Clipboard }

func runAsync(app *gfx.Engine, ctx context.Context) <-chan error {
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	return done
}

func waitRun(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
		return nil
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestHeadlessRunStopsOnContextCancel(t *testing.T) {
	app := gfx.New(gfx.Headless(200, 100))
	ctx, cancel := context.WithCancel(context.Background())
	done := runAsync(app, ctx)
	cancel()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
	if !app.IsClosed() {
		t.Fatal("engine is still open after Run returned")
	}
}

func TestHeadlessRunStopsOnClose(t *testing.T) {
	app := gfx.New(gfx.Headless(200, 100))
	done := runAsync(app, context.Background())
	app.Close()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
}

func TestCustomRunPresentsFramesAndClosesDriverOnce(t *testing.T) {
	drv := new(countingDriver)
	app := gfx.New(gfx.Custom(drv, 200, 100), gfx.WithScaleFactor(2))
	app.Mount(element.View("hello").Style(style.S().Width(style.Px(50))))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := runAsync(app, ctx)
	waitFor(t, func() bool { return drv.renders.Load() > 0 })
	cancel()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
	if got := drv.closes.Load(); got != 1 {
		t.Fatalf("driver closed %d times, want 1", got)
	}
	if w, h := drv.w.Load(), drv.h.Load(); w != 400 || h != 200 {
		t.Fatalf("driver size = %dx%d px, want 400x200", w, h)
	}
}

func TestRunCannotBeCalledTwice(t *testing.T) {
	app := gfx.New(gfx.Headless(10, 10))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := app.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background()); err == nil {
		t.Fatal("second Run() = nil, want error")
	}
}

func TestRunAfterCloseReturnsImmediately(t *testing.T) {
	drv := new(countingDriver)
	app := gfx.New(gfx.Custom(drv, 10, 10))
	app.Close()
	if err := waitRun(t, runAsync(app, context.Background())); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
	if got := drv.closes.Load(); got != 1 {
		t.Fatalf("driver closed %d times, want 1", got)
	}
}

func TestWindowHostIsLazy(t *testing.T) {
	app := gfx.New(gfx.Window(gfx.WithTitle("t"), gfx.WithSize(320, 240)))
	defer app.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := app.Run(ctx); err != nil {
		t.Fatalf("Run() with a cancelled context = %v, want nil", err)
	}
}

func TestWindowRunReportsOpenErrors(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("a browser canvas is required")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("KITE_GFX_BACKEND", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("DISPLAY", "")
	}
	app := gfx.New(gfx.Window())
	defer app.Close()
	err := waitRun(t, runAsync(app, context.Background()))
	switch runtime.GOOS {
	case "darwin":
		if err == nil {
			t.Fatal("Run() = nil off the main thread, want an error")
		}
	case "linux":
		if err == nil {
			t.Fatal("Run() = nil without WAYLAND_DISPLAY/DISPLAY, want an error")
		}
	default:
		if !errors.Is(err, gfx.ErrUnsupportedPlatform) {
			t.Fatalf("Run() = %v, want ErrUnsupportedPlatform", err)
		}
	}
}

func TestHostDefaults(t *testing.T) {
	headless := gfx.New(gfx.Headless(10, 10))
	defer headless.Close()
	if headless.Clipboard() != nil {
		t.Fatal("headless engine has a clipboard by default")
	}
	if headless.ScaleFactor() != 1 {
		t.Fatalf("headless scale = %v, want 1", headless.ScaleFactor())
	}

	clip := fakeClipboard{}
	custom := gfx.New(gfx.Custom(nil, 10, 10), gfx.WithClipboard(clip), gfx.WithScaleFactor(3))
	defer custom.Close()
	if custom.Clipboard() != gfx.Clipboard(clip) {
		t.Fatal("WithClipboard was not applied")
	}
	if custom.ScaleFactor() != 3 {
		t.Fatalf("custom scale = %v, want 3", custom.ScaleFactor())
	}

	window := gfx.New(gfx.Window())
	defer window.Close()
	if window.Clipboard() == nil {
		t.Fatal("window engine has no clipboard by default")
	}
}
