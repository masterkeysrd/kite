package offscreen_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
)

type countingFrames struct {
	uploads, renders atomic.Int32
	w, h             atomic.Int32
	list             *backend.DisplayList
}

var _ offscreen.Frames = (*countingFrames)(nil)

func (f *countingFrames) UploadTextures(uploads []backend.TextureUpload) error {
	f.uploads.Add(int32(len(uploads)))
	return nil
}

func (f *countingFrames) BeginFrame() backend.Surface {
	if f.list == nil {
		f.list = backend.NewDisplayList()
	}
	f.list.Reset()
	return f.list
}

func (f *countingFrames) EndFrame() error {
	f.renders.Add(1)
	vp, scale := f.list.Viewport()
	f.w.Store(int32(vp.Width * scale))
	f.h.Store(int32(vp.Height * scale))
	return nil
}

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

func TestOffscreenCustomRunPresentsFrames(t *testing.T) {
	frames := new(countingFrames)
	app := offscreen.New(offscreen.Config{
		Width:       200,
		Height:      100,
		ScaleFactor: 2,
		Frames:      frames,
	})
	app.Mount(element.View("hello").Style(style.S().Width(style.Px(50))))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := runAsync(app, ctx)
	waitFor(t, func() bool { return frames.renders.Load() > 0 })
	cancel()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
	if w, h := frames.w.Load(), frames.h.Load(); w != 400 || h != 200 {
		t.Fatalf("presented size = %dx%d px, want 400x200", w, h)
	}
}

func TestOffscreenFramesReceiveUploadsAndLists(t *testing.T) {
	frames := new(countingFrames)
	eng := offscreen.New(offscreen.Config{
		Width:       200,
		Height:      100,
		ScaleFactor: 2,
		Frames:      frames,
	})
	eng.Mount(element.View("hello").Style(style.S().Width(style.Px(80))))
	eng.Flush()
	if err := eng.Err(); err != nil {
		t.Fatalf("Flush() err = %v", err)
	}
	if frames.renders.Load() == 0 {
		t.Fatal("expected a presented display list")
	}
	if frames.uploads.Load() == 0 {
		t.Fatal("expected texture uploads for the glyphs of the text")
	}
	eng.Close()
	if err := eng.Err(); err != nil {
		t.Fatalf("Err() after Close = %v", err)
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
	app := offscreen.New(offscreen.Config{Width: 10, Height: 10, Frames: new(countingFrames)})
	app.Close()
	if err := waitRun(t, runAsync(app, context.Background())); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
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
