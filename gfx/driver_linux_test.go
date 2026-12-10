//go:build linux

package gfx

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
	"github.com/masterkeysrd/kite/kitex"
)

type stubWaylandWindow struct {
	platform.Window
	display, surface uintptr
}

func (w stubWaylandWindow) WaylandSurface() (uintptr, uintptr) { return w.display, w.surface }

type stubX11Window struct {
	platform.Window
	display, window uintptr
}

func (w stubX11Window) X11Surface() (uintptr, uintptr) { return w.display, w.window }

type stubUnsupportedWindow struct{ platform.Window }

func TestNewDriverLinuxSelection(t *testing.T) {
	if _, err := newDriver(stubWaylandWindow{}, false, rendererSettings{}); err == nil || !strings.Contains(err.Error(), "Wayland") {
		t.Fatalf("stubWaylandWindow(0,0) err = %v, want Wayland error", err)
	}
	if _, err := newDriver(stubX11Window{}, false, rendererSettings{}); err == nil || !strings.Contains(err.Error(), "X11") {
		t.Fatalf("stubX11Window(0,0) err = %v, want X11 error", err)
	}
	if _, err := newDriver(stubUnsupportedWindow{}, false, rendererSettings{}); err == nil {
		t.Fatal("expected error for unsupported Linux window")
	}
}

func TestLinuxWindowRunSmoke(t *testing.T) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no DISPLAY or WAYLAND_DISPLAY available")
	}
	app := New(Window(WithTitle("smoke"), WithSize(240, 160)))
	defer app.Close()
	CreateRoot(app).Render(View(ViewProps{
		Style: style.S().Width(style.Px(240)).Height(style.Px(160)).Background(style.Hex("#204060")),
	}, kitex.Text("Hello Linux")))

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	err := app.Run(ctx)
	if vulkan.IsUnavailable(err) {
		t.Skipf("Vulkan unavailable: %v", err)
	}
	if err != nil {
		t.Fatalf("app.Run: %v", err)
	}
}

func TestLinuxWindowRunSmokeBuiltinCSD(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no WAYLAND_DISPLAY available")
	}
	t.Setenv("KITE_WAYLAND_DECOR", "builtin")
	app := New(Window(WithTitle("builtin-csd-vulkan"), WithSize(240, 160)))
	defer app.Close()
	CreateRoot(app).Render(View(ViewProps{
		Style: style.S().Width(style.Px(240)).Height(style.Px(160)).Background(style.Hex("#204060")),
	}, kitex.Text("Hello Builtin CSD")))

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	err := app.Run(ctx)
	if vulkan.IsUnavailable(err) {
		t.Skipf("Vulkan unavailable: %v", err)
	}
	if err != nil {
		t.Fatalf("app.Run: %v", err)
	}
}
