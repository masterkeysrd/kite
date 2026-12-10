package gfx_test

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
)

func TestRunWithCancelledContextOpensNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	mounted := false
	cfg := gfx.WindowConfig{Title: "t", Width: 320, Height: 240}
	err := gfx.Run(ctx, cfg, func(*gfx.WindowHandle) { mounted = true })
	if err != nil {
		t.Fatalf("Run() with a cancelled context = %v, want nil", err)
	}
	if !mounted {
		t.Error("mount callback was not called")
	}
}

func TestRunReportsOpenErrors(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("a browser canvas is required")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("KITE_GFX_BACKEND", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("DISPLAY", "")
	}
	done := make(chan error, 1)
	go func() { done <- gfx.Run(context.Background(), gfx.WindowConfig{}, nil) }()
	var err error
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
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

func TestRunRejectsInvalidAppConfigBeforeOpening(t *testing.T) {
	bad := gfx.AppConfig{Renderer: gfx.RendererConfig{Driver: gfx.GPUDriver(99)}}
	if _, err := gfx.NewApp(bad); err == nil {
		t.Fatal("NewApp accepted an unknown driver")
	}
}

func TestAddWindowEngineHasClipboard(t *testing.T) {
	app, err := gfx.NewApp(gfx.AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	win := app.AddWindow(gfx.WindowConfig{})
	defer win.Engine().Close()
	if win.Engine().Clipboard() == nil {
		t.Fatal("window engine has no clipboard by default")
	}
}
