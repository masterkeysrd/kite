package gfx_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
	"github.com/masterkeysrd/kite/kitex"
)

func TestLinuxWindowRunSmoke(t *testing.T) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no DISPLAY or WAYLAND_DISPLAY available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	cfg := gfx.WindowConfig{Title: "smoke", Width: 240, Height: 160}
	err := gfx.Run(ctx, cfg, func(w *gfx.WindowHandle) {
		gfx.CreateRoot(w.Engine()).Render(gfx.View(gfx.ViewProps{
			Style: smokeStyle(),
		}, kitex.Text("Hello Linux")))
	})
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
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	cfg := gfx.WindowConfig{Title: "builtin-csd-vulkan", Width: 240, Height: 160}
	err := gfx.Run(ctx, cfg, func(w *gfx.WindowHandle) {
		gfx.CreateRoot(w.Engine()).Render(gfx.View(gfx.ViewProps{
			Style: smokeStyle(),
		}, kitex.Text("Hello Builtin CSD")))
	})
	if vulkan.IsUnavailable(err) {
		t.Skipf("Vulkan unavailable: %v", err)
	}
	if err != nil {
		t.Fatalf("app.Run: %v", err)
	}
}

func smokeStyle() style.Style {
	return style.S().
		Width(style.Px(240)).
		Height(style.Px(160)).
		Background(style.Hex("#204060"))
}
