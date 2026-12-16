package gfx_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
	"github.com/masterkeysrd/kite/kitex"
)

func runSmoke(ctx context.Context, cfg gfx.WindowConfig, text kitex.Node) error {
	b, err := skyglow.New(skyglow.Config{})
	if err != nil {
		return err
	}
	app, err := gfx.New(b, gfx.AppConfig{})
	if err != nil {
		_ = b.Close()
		return err
	}
	w := testWindow(app, cfg)
	ui.CreateRoot(w.Body()).Render(ui.Box(ui.BoxProps{
		Style: smokeStyle(),
	}, text))
	return app.Run(ctx)
}

func TestLinuxWindowRunSmoke(t *testing.T) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no DISPLAY or WAYLAND_DISPLAY available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	cfg := gfx.WindowConfig{Title: "smoke", Width: 240, Height: 160}
	err := runSmoke(ctx, cfg, kitex.Text("Hello Linux"))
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
	err := runSmoke(ctx, cfg, kitex.Text("Hello Builtin CSD"))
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
