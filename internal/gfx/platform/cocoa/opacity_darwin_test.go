//go:build darwin

package cocoa

import (
	"math"
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestWindowOpacityTarget(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(contract.WindowOptions{
			Title:         "OpacityTest",
			Width:         320,
			Height:        240,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: contract.TitleBarCustom,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		target, ok := any(w).(contract.OpacityTarget)
		if !ok {
			t.Fatal("cocoa Window must implement contract.OpacityTarget")
		}
		if got := target.Opacity(); got != 1.0 {
			t.Fatalf("initial Opacity() = %v, want 1", got)
		}
		if got := w.native.AlphaValue(); got != 1.0 {
			t.Fatalf("initial native AlphaValue() = %v, want 1", got)
		}

		if !target.SetOpacity(0.4) {
			t.Fatal("SetOpacity(0.4) = false, want true on macOS")
		}
		if got := target.Opacity(); got != 0.4 {
			t.Fatalf("Opacity() after SetOpacity(0.4) = %v, want 0.4", got)
		}
		if got := w.native.AlphaValue(); got < 0.39 || got > 0.41 {
			t.Fatalf("native AlphaValue() = %v, want ~0.4", got)
		}

		// Out-of-range values clamp; NaN maps to fully opaque.
		target.SetOpacity(-1)
		if got := target.Opacity(); got != 0 {
			t.Fatalf("Opacity() after SetOpacity(-1) = %v, want 0", got)
		}
		target.SetOpacity(2)
		if got := target.Opacity(); got != 1 {
			t.Fatalf("Opacity() after SetOpacity(2) = %v, want 1", got)
		}
	})
}

func TestWindowInitialOpacity(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(contract.WindowOptions{
			Title:     "InitialOpacityTest",
			Width:     320,
			Height:    240,
			Resizable: true,
			Hidden:    true,
			Opacity:   0.5,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if got := w.Opacity(); got != 0.5 {
			t.Fatalf("Opacity() = %v, want 0.5 from WindowOptions.Opacity", got)
		}
		if got := w.native.AlphaValue(); got < 0.49 || got > 0.51 {
			t.Fatalf("native AlphaValue() = %v, want ~0.5", got)
		}
	})
}

func TestWindowTransparentSurfaceOptIn(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		customWin, err := app.OpenWindow(contract.WindowOptions{
			Title:         "TransparentCustom",
			Width:         320,
			Height:        240,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: contract.TitleBarCustom,
			Transparent:   true,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow custom: %v", err)
		}
		defer customWin.Close()

		cw := customWin.(*Window)
		if !cw.transparent {
			t.Fatal("expected transparent == true for TitleBarCustom + Transparent")
		}
		if !cw.TransparentSurface() {
			t.Fatal("expected TransparentSurface() == true for transparent custom-titlebar window")
		}

		titledWin, err := app.OpenWindow(contract.WindowOptions{
			Title:       "TransparentTitled",
			Width:       320,
			Height:      240,
			Resizable:   true,
			Hidden:      true,
			Transparent: true,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow titled: %v", err)
		}
		defer titledWin.Close()

		tw := titledWin.(*Window)
		if !tw.transparent {
			t.Fatal("expected transparent == true for transparent titled window")
		}
		if !tw.TransparentSurface() {
			t.Fatal("expected TransparentSurface() == true for transparent titled window")
		}
		if tw.native.IsOpaque() {
			t.Fatal("expected NSWindow.IsOpaque() == false for transparent titled window without backdrop")
		}
		if tw.layer.IsOpaque() {
			t.Fatal("expected CAMetalLayer.IsOpaque() == false for transparent titled window")
		}
	})
}

func TestWindowTransparentSurvivesBackdropNone(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(contract.WindowOptions{
			Title:         "TransparentBackdropNone",
			Width:         320,
			Height:        240,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: contract.TitleBarCustom,
			Transparent:   true,
			Backdrop:      theme.BackdropWindow,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if w.SetBackdrop(theme.BackdropNone) {
			t.Fatal("SetBackdrop(BackdropNone) = true, want false")
		}
		if !w.TransparentSurface() {
			t.Fatal("expected TransparentSurface() == true after clearing backdrop on a transparent window")
		}
		if w.native.IsOpaque() {
			t.Fatal("expected native window to stay non-opaque after SetBackdrop(BackdropNone)")
		}
		if !w.layer.IsNil() && w.layer.IsOpaque() {
			t.Fatal("expected layer to stay non-opaque after SetBackdrop(BackdropNone)")
		}
	})
}

func TestWindowBackdropMaterialOverride(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(contract.WindowOptions{
			Title:     "MaterialOverride",
			Width:     320,
			Height:    240,
			Resizable: true,
			Hidden:    true,
			Backdrop:  theme.BackdropWindow,
			MacOS: contract.MacOSWindowConfig{
				BackdropMaterial: contract.MacOSBackdropSidebar,
			},
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if w.macosCfg.BackdropMaterial != contract.MacOSBackdropSidebar {
			t.Fatalf("macosCfg.BackdropMaterial = %v, want Sidebar", w.macosCfg.BackdropMaterial)
		}
		if !w.backdropActive {
			t.Fatal("expected BackdropActive() == true")
		}
		if w.effectView.IsNil() {
			t.Fatal("expected a vibrancy effect view after fallback resolution")
		}
		if got := w.effectView.Material(); got != nsVisualEffectMaterialSidebar {
			t.Fatalf("effectView material = %d, want Sidebar (%d)", got, nsVisualEffectMaterialSidebar)
		}
	})
}

func TestWindowGPUDriverPreference(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(contract.WindowOptions{
			Title:  "GPUDriverPref",
			Width:  320,
			Height: 240,
			Hidden: true,
			MacOS: contract.MacOSWindowConfig{
				GPUDriver: contract.MacOSGPUVulkan,
			},
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if got := w.GPUDriverPreference(); got != contract.MacOSGPUVulkan {
			t.Fatalf("GPUDriverPreference() = %v, want Vulkan", got)
		}
	})
}

func TestClampOpacity(t *testing.T) {
	tests := []struct {
		name string
		in   float32
		want float32
	}{
		{"zero stays zero", 0, 0},
		{"half", 0.5, 0.5},
		{"one stays one", 1, 1},
		{"negative clamps to zero", -2, 0},
		{"above one clamps to one", 3.5, 1},
		{"NaN maps to fully opaque", float32(math.NaN()), 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := clampOpacity(tc.in); got != tc.want {
				t.Errorf("clampOpacity(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}
