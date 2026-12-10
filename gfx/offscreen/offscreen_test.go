package offscreen_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
)

type countingDriver struct {
	renders, closes atomic.Int32
	w, h            atomic.Int32
}

var (
	_ gfx.Driver  = (*countingDriver)(nil)
	_ gfx.Surface = (*countingDriver)(nil)
)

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

func TestOffscreenRunStopsOnContextCancel(t *testing.T) {
	app := offscreen.New(offscreen.Config{Width: 200, Height: 100})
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

func TestOffscreenRunStopsOnClose(t *testing.T) {
	app := offscreen.New(offscreen.Config{Width: 200, Height: 100})
	done := runAsync(app, context.Background())
	app.Close()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
}

func TestOffscreenCustomRunPresentsFramesAndClosesDriverOnce(t *testing.T) {
	drv := new(countingDriver)
	app := offscreen.New(offscreen.Config{
		Width:       200,
		Height:      100,
		ScaleFactor: 2,
		Driver:      drv,
		Surface:     drv,
	})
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

type splitDriver struct {
	uploads, closes atomic.Int32
}

var _ gfx.Driver = (*splitDriver)(nil)

func (d *splitDriver) UploadAtlas([]gfx.AtlasUpload) error { d.uploads.Add(1); return nil }
func (d *splitDriver) Close() error                        { d.closes.Add(1); return nil }

type splitSurface struct {
	resizes, renders, closes atomic.Int32
}

var _ gfx.Surface = (*splitSurface)(nil)

func (s *splitSurface) Resize(int, int, float32) error { s.resizes.Add(1); return nil }
func (s *splitSurface) Render(*gfx.Scene) error        { s.renders.Add(1); return nil }
func (s *splitSurface) Close() error                   { s.closes.Add(1); return nil }

func TestOffscreenCustomSeparateDriverAndSurface(t *testing.T) {
	drv := new(splitDriver)
	surf := new(splitSurface)
	eng := offscreen.New(offscreen.Config{
		Width:       200,
		Height:      100,
		ScaleFactor: 2,
		Driver:      drv,
		Surface:     surf,
	})
	eng.Mount(element.View("hello").Style(style.S().Width(style.Px(80))))
	eng.Flush()
	if err := eng.Err(); err != nil {
		t.Fatalf("Flush() err = %v", err)
	}
	if drv.uploads.Load() == 0 {
		t.Fatal("expected atlas uploads on separate Driver")
	}
	if surf.resizes.Load() == 0 || surf.renders.Load() == 0 {
		t.Fatalf("expected Resize/Render on separate Surface, got resizes=%d renders=%d",
			surf.resizes.Load(), surf.renders.Load())
	}
	eng.Close()
	if err := eng.Err(); err != nil {
		t.Fatalf("Err() after Close = %v", err)
	}
	if drv.closes.Load() != 1 || surf.closes.Load() != 1 {
		t.Fatalf("expected both closed once, got driver=%d surface=%d",
			drv.closes.Load(), surf.closes.Load())
	}
}

func TestRunCannotBeCalledTwice(t *testing.T) {
	app := offscreen.New(offscreen.Config{Width: 10, Height: 10})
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
	app := offscreen.New(offscreen.Config{Width: 10, Height: 10, Driver: drv, Surface: drv})
	app.Close()
	if err := waitRun(t, runAsync(app, context.Background())); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
	if got := drv.closes.Load(); got != 1 {
		t.Fatalf("driver closed %d times, want 1", got)
	}
}

func TestOffscreenDefaults(t *testing.T) {
	headless := offscreen.New(offscreen.Config{})
	defer headless.Close()
	if headless.Clipboard() != nil {
		t.Fatal("headless engine has a clipboard by default")
	}
	if headless.ScaleFactor() != 1 {
		t.Fatalf("headless scale = %v, want 1", headless.ScaleFactor())
	}

	clip := fakeClipboard{}
	custom := offscreen.New(offscreen.Config{
		Width:       10,
		Height:      10,
		Clipboard:   clip,
		ScaleFactor: 3,
	})
	defer custom.Close()
	if custom.Clipboard() != gfx.Clipboard(clip) {
		t.Fatal("Config.Clipboard was not applied")
	}
	if custom.ScaleFactor() != 3 {
		t.Fatalf("custom scale = %v, want 3", custom.ScaleFactor())
	}
}
