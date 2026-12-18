package gfx_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestCaptureSurfaces(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode gfx.PopupSurface
	}{
		{"overlay", gfx.PopupSurfaceOverlay},
		{"window", gfx.PopupSurfaceWindow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCaptureSurface(t, tc.mode)
		})
	}
}

func checkCaptureSurface(t *testing.T, mode gfx.PopupSurface) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	d := gfxtest.NewDriver()
	d.EnablePopupWindows()
	app := gfxtest.NewApp(t, gfx.AppConfig{Fonts: gfx.NewFontRegistry()}, d)
	win := app.CreateWindow(gfx.WindowConfig{Width: 300, Height: 200})
	win.Body().AppendChild(
		element.Box("parent").Style(style.S().Background(style.RGB(255, 0, 0))),
	)
	panel := app.CreatePanel(gfx.PanelConfig{Width: 120, Height: 90})
	popup := app.CreatePopup(win, gfx.PopupConfig{
		Width:        80,
		Height:       40,
		PopupSurface: mode,
	})
	popup.Body().AppendChild(
		element.Box("local").Style(style.S().Background(style.RGB(0, 255, 0))),
	)

	if _, err := win.Capture().Await(ctx); err == nil {
		t.Fatal("closed window captured")
	}

	app.OnStart(func(ctx context.Context) error {
		if _, err := win.Open().Await(ctx); err != nil {
			return err
		}
		_, err := panel.Open().Await(ctx)

		return err
	})

	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	defer func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()

	for range 2 {
		select {
		case <-d.Opened():
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	d.WaitForIdle()
	if _, err := panel.Capture().Await(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := popup.Open().Await(ctx); err != nil {
		t.Fatal(err)
	}
	popup.ShowAt(gfx.Rect{Origin: gfx.Point{X: 90, Y: 60}}, gfx.Placement{})
	d.WaitForIdle()

	checkPopupRecording(t, ctx, popup)

	f, err := win.Capture().Await(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.SVG(), "#00ff00") != (mode == gfx.PopupSurfaceOverlay) {
		t.Fatal("wrong overlay inclusion")
	}

	popup.Hide()
	d.WaitForIdle()
	_, captureErr := popup.Capture().Await(ctx)
	if mode == gfx.PopupSurfaceOverlay && captureErr == nil {
		t.Fatal("hidden overlay captured")
	}

	popup.Destroy()
	d.WaitForIdle()
	if _, err := popup.Capture().Await(ctx); err == nil {
		t.Fatal("destroyed popup captured")
	}

	panel.Close()
	wait, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	if _, err := panel.Capture().Await(wait); err == nil || wait.Err() != nil {
		t.Fatalf("capture behind close did not reject promptly: %v", err)
	}
}

func checkPopupRecording(t *testing.T, ctx context.Context, popup *gfx.PopupHandle) {
	t.Helper()

	for range 2 {
		f, err := popup.Capture().Await(ctx)
		if err != nil {
			t.Fatal(err)
		}
		size, _ := f.List.Viewport()
		svg := f.SVG()
		local := !strings.Contains(svg, "#ff0000") && strings.Contains(svg, "#00ff00")
		if size.Width != 80 || size.Height != 40 || f.Image != nil ||
			!local || !strings.Contains(svg, "data:image") {
			t.Fatalf("unexpected popup recording: size=%v bytes=%d", size, len(svg))
		}
	}
}

func TestCapturePixels(t *testing.T) {
	cfg := headless.Config{GPU: headless.GPUOffscreen, ScaleFactor: 2}
	probe := headless.New(cfg)
	if err := probe.Start(backend.StartOptions{}); err != nil {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	app, err := gfx.New(headless.New(cfg), gfx.AppConfig{Fonts: gfx.NewFontRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	win := app.CreateWindow(gfx.WindowConfig{Width: 80, Height: 60})
	box := element.Box(style.S().Height(style.Px(40)).Background(style.RGB(255, 0, 0)))
	win.Body().AppendChild(box)
	var result gfx.Frame
	app.OnStart(func(ctx context.Context) error {
		defer app.Quit()
		if _, err := win.Open().Await(ctx); err != nil {
			return err
		}
		win.Post(func() {
			box.SetStyle(style.S().Height(style.Px(40)).Background(style.RGB(0, 255, 0)))
		})
		frame, err := win.Capture().Await(ctx)
		result = frame

		return err
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := app.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if result.Image == nil || !strings.Contains(result.SVG(), "#00ff00") {
		t.Fatal("missing updated recording or pixels")
	}
	bounds := result.Image.Bounds()
	pixel := result.Image.RGBAAt(20, 20)
	if bounds.Dx() != 160 || bounds.Dy() != 120 || pixel.G != 255 || pixel.R != 0 {
		t.Fatalf("capture bounds %v, pixel %v", bounds, pixel)
	}
}

func BenchmarkCapture(b *testing.B) {
	app, err := gfx.New(
		headless.New(headless.Config{}),
		gfx.AppConfig{Fonts: gfx.NewFontRegistry()},
	)
	if err != nil {
		b.Fatal(err)
	}
	win := app.CreateWindow(gfx.WindowConfig{})
	win.Body().AppendChild(element.Box("capture"))
	app.OnStart(func(ctx context.Context) error {
		if _, err := win.Open().Await(ctx); err != nil {
			return err
		}
		for b.Loop() {
			if _, err := win.Capture().Await(ctx); err != nil {
				return err
			}
		}
		app.Quit()

		return nil
	})
	if err := app.Run(b.Context()); err != nil {
		b.Fatal(err)
	}
}
