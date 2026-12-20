package gfxtest_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

type countingFrames struct {
	definitions, renders atomic.Int32
	w, h                 atomic.Int32
}

var _ gfxtest.Frames = (*countingFrames)(nil)

func (f *countingFrames) Record(list *backend.DisplayList) error {
	for range list.Defines() {
		f.definitions.Add(1)
	}
	f.renders.Add(1)

	vp, scale := list.Viewport()
	f.w.Store(int32(vp.Width * scale))
	f.h.Store(int32(vp.Height * scale))
	return nil
}

func runAsync(app *gfx.App, ctx context.Context) <-chan error {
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

func TestClickIntervalFromTraits(t *testing.T) {
	for _, tc := range []struct {
		interval time.Duration
		want     int
	}{
		{0, 1},
		{100 * time.Millisecond, 0},
	} {
		env := gfxtest.New(t, gfxtest.Config{Headless: gfxtest.WindowConfig{
			Start: time.Unix(1000, 0), Width: 200, Height: 100,
			Traits: backend.Traits{DoubleClickInterval: tc.interval},
		}})
		doubles := 0
		env.Window.Body().AddEventListener(event.EventDblClick, func(event.Event) { doubles++ })
		env.Click(5, 5)
		env.Window.Driver.Advance(200 * time.Millisecond)
		env.Click(5, 5)
		if doubles != tc.want {
			t.Errorf("interval %v: double clicks = %d, want %d", tc.interval, doubles, tc.want)
		}
	}
}

func TestSteppedRecording(t *testing.T) {
	for _, tc := range []struct {
		name   string
		frames gfxtest.Frames
	}{
		{name: "discard"},
		{name: "borrow", frames: new(countingFrames)},
		{name: "copy", frames: new(gfxtest.Recorder)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			win := gfxtest.NewWindow(t, gfxtest.WindowConfig{Frames: tc.frames})
			native := win.Driver.Windows()[0]
			for i, width := range []float32{100, 200, 300} {
				native.Resize(width, 100, 1)
				win.Flush()
				if native.LastList() != nil || native.FrameCount() != i+1 {
					t.Fatalf("step %d: expected one draw without backend retention", i)
				}
				checkObserver(t, tc.frames, i+1, width)
			}
		})
	}
}

func checkObserver(t *testing.T, frames gfxtest.Frames, count int, width float32) {
	t.Helper()
	switch f := frames.(type) {
	case *countingFrames:
		if int(f.renders.Load()) != count || f.w.Load() != int32(width) {
			t.Fatalf("draws = %d, width = %d", f.renders.Load(), f.w.Load())
		}
	case *gfxtest.Recorder:
		if f.FrameCount() != count || f.LastScene().Viewport.Width != width {
			t.Fatalf("draws = %d, viewport = %v", f.FrameCount(), f.LastScene().Viewport)
		}
		if first, _ := f.Lists()[0].Viewport(); first.Width != 100 {
			t.Fatalf("first frame changed: %v", first)
		}
	}
}

func TestSteppedHostBinding(t *testing.T) {
	win := gfxtest.NewWindow(t, gfxtest.WindowConfig{})
	doc := win.Document()
	if doc.Host() != win {
		t.Fatal("stepped window does not host its document")
	}

	handle := gfx.WindowOf(doc)
	if handle == nil || doc.Host() != win {
		t.Fatal("looking up a window handle changed its host")
	}

	var calls int
	handle.OnReadyToShow(func(ev event.Event) {
		calls++
		if ev.Target() != win || ev.CurrentTarget() != win {
			t.Error("ready event did not reach the bound host")
		}
	})
	win.Flush()
	if calls != 1 {
		t.Errorf("ready calls = %d, want one", calls)
	}
}

func TestSteppedDriver(t *testing.T) {
	start := time.Unix(1000, 0)
	frames := new(countingFrames)
	win := gfxtest.NewWindow(t, gfxtest.WindowConfig{Start: start, Frames: frames})
	win.Flush()
	win.Driver.Windows()[0].Resize(130, 75, 2)
	win.Driver.Advance(time.Second)
	var stamp time.Time
	win.RequestAnimationFrame(func(now time.Time) { stamp = now })
	win.Flush()
	if !stamp.Equal(start.Add(time.Second)) {
		t.Fatalf("animation timestamp = %v", stamp)
	}
	if frames.w.Load() != 260 || frames.h.Load() != 150 {
		t.Fatalf("resized frame = %dx%d", frames.w.Load(), frames.h.Load())
	}
}

func TestOffscreenRunStopsOnContextCancel(t *testing.T) {
	fp := gfxtest.NewDriver()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.CreateWindow(gfx.WindowConfig{Width: 200, Height: 100})
	app.OnStart(func(ctx context.Context) error { _, err := win.Open().Await(ctx); return err })
	ctx, cancel := context.WithCancel(context.Background())
	done := runAsync(app, ctx)
	native := waitOpened(t, fp)
	cancel()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
	if !native.Closed() {
		t.Fatal("engine is still open after Run returned")
	}
}

func TestOffscreenRunStopsOnClose(t *testing.T) {
	fp := gfxtest.NewDriver()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.CreateWindow(gfx.WindowConfig{Width: 200, Height: 100})
	app.OnStart(func(ctx context.Context) error { _, err := win.Open().Await(ctx); return err })
	done := runAsync(app, context.Background())
	waitOpened(t, fp)
	win.Close()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
}

func TestOffscreenCustomRunPresentsFrames(t *testing.T) {
	frames := new(countingFrames)
	app := gfxtest.NewWindow(t, gfxtest.WindowConfig{
		Width:       200,
		Height:      100,
		ScaleFactor: 2,
		Frames:      frames,
	})
	app.Body().AppendChild(element.Box("hello").Style(style.S().Width(style.Px(50))))
	app.Flush()
	if frames.renders.Load() == 0 {
		t.Fatal("missing presented frame")
	}
	if w, h := frames.w.Load(), frames.h.Load(); w != 400 || h != 200 {
		t.Fatalf("presented size = %dx%d px, want 400x200", w, h)
	}
}

func TestOffscreenFramesReceiveUploadsAndLists(t *testing.T) {
	frames := new(countingFrames)
	eng := gfxtest.NewWindow(t, gfxtest.WindowConfig{
		Width:       200,
		Height:      100,
		ScaleFactor: 2,
		Frames:      frames,
	})
	eng.Body().AppendChild(element.Box("hello").Style(style.S().Width(style.Px(80))))
	eng.Flush()
	if err := eng.Err(); err != nil {
		t.Fatalf("Flush() err = %v", err)
	}
	if frames.renders.Load() == 0 {
		t.Fatal("expected a presented display list")
	}
	if frames.definitions.Load() == 0 {
		t.Fatal("expected texture definitions for the glyphs of the text")
	}
	eng.Close()
	if err := eng.Err(); err != nil {
		t.Fatalf("Err() after Close = %v", err)
	}
}

func TestRunCannotBeCalledTwice(t *testing.T) {
	app := gfxtest.NewApp(t, gfx.AppConfig{}, gfxtest.NewDriver())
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
	app := gfxtest.NewApp(t, gfx.AppConfig{}, gfxtest.NewDriver())
	app.Quit()
	if err := waitRun(t, runAsync(app, context.Background())); err != nil {
		t.Fatalf("Run() = %v, want nil", err)
	}
}

func TestOffscreenDefaults(t *testing.T) {
	headless := gfxtest.NewWindow(t, gfxtest.WindowConfig{})
	defer headless.Close()
	board := headless.Clipboard()
	if board == nil || headless.Platform().ClipboardProvider() != board {
		t.Fatal("expected the default memory clipboard")
	}
	if headless.ScaleFactor() != 1 {
		t.Fatalf("headless scale = %v, want 1", headless.ScaleFactor())
	}

	clip := new(clipboard.Memory)
	custom := gfxtest.NewWindow(t, gfxtest.WindowConfig{
		Width:       10,
		Height:      10,
		Clipboard:   clip,
		ScaleFactor: 3,
	})
	defer custom.Close()
	if custom.Clipboard() != nil || custom.Platform().ClipboardProvider() != clip {
		t.Fatal("Config.Clipboard was not applied")
	}
	if custom.ScaleFactor() != 3 {
		t.Fatalf("custom scale = %v, want 3", custom.ScaleFactor())
	}
}
