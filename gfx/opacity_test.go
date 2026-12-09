package gfx

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
)

// TestResolveAppWindowConfigTransparentDefault verifies the transparent
// WindowConfig defaults and zero-value safety of the per-OS config blocks.
func TestResolveAppWindowConfigTransparentDefault(t *testing.T) {
	zero := resolveAppWindowConfig(WindowConfig{})
	if zero.Transparent || zero.WindowOptions.Opacity != 0 {
		t.Fatal("zero WindowConfig must stay non-transparent with unset opacity")
	}
	if zero.clearColorSet {
		t.Fatal("zero WindowConfig must not mark a clear color as explicitly set")
	}
	if zero.clearColor != (style.Color{}) && zero.clearColor == style.Hex("#edf3f5") == false {
		t.Fatalf("zero WindowConfig clearColor = %+v, want default opaque", zero.clearColor)
	}
	if zero.MacOS != (MacOSWindowConfig{}) || zero.Windows != (WindowsWindowConfig{}) || zero.Linux != (LinuxWindowConfig{}) {
		t.Fatal("zero WindowConfig must carry zero-value (Auto) per-OS configs")
	}

	trans := resolveAppWindowConfig(WindowConfig{Transparent: true})
	if !trans.Transparent {
		t.Fatal("Transparent flag must thread through")
	}
	if trans.clearColor != style.Transparent {
		t.Fatalf("transparent WindowConfig clearColor = %+v, want style.Transparent", trans.clearColor)
	}
	if trans.clearColorSet {
		t.Fatal("transparent default clear color must not be marked explicitly set")
	}
	if trans.WindowOptions.Transparent != true {
		t.Fatal("Transparent must thread into WindowOptions")
	}

	explicit := resolveAppWindowConfig(WindowConfig{Transparent: true, ClearColor: style.RGB(1, 2, 3)})
	if explicit.clearColor != style.RGB(1, 2, 3) || !explicit.clearColorSet {
		t.Fatal("explicit ClearColor must override the transparent default")
	}

	cfg := WindowConfig{
		Opacity:   0.75,
		MacOS:     MacOSWindowConfig{BackdropMaterial: MacOSBackdropLiquidGlass, GPUDriver: MacOSGPUVulkan},
		Windows:   WindowsWindowConfig{BackdropMaterial: WindowsBackdropMica, CornerPreference: WindowsCornerRoundSmall},
		Linux:     LinuxWindowConfig{DisplayBackend: LinuxBackendWayland, WaylandDecoration: LinuxDecorLibdecor, BackdropMode: LinuxBackdropBlur},
	}
	resolved := resolveAppWindowConfig(cfg)
	if resolved.WindowOptions.Opacity != 0.75 {
		t.Fatalf("Opacity = %v, want 0.75", resolved.WindowOptions.Opacity)
	}
	if resolved.MacOS != cfg.MacOS || resolved.Windows != cfg.Windows || resolved.Linux != cfg.Linux {
		t.Fatal("per-OS configs must thread into WindowOptions")
	}
}

// TestResolvePanelConfigTransparentDefault verifies PanelConfig threading and
// zero-value safety.
func TestResolvePanelConfigTransparentDefault(t *testing.T) {
	zero := resolvePanelConfig(PanelConfig{})
	if zero.transparent || zero.opacity != 0 {
		t.Fatal("zero PanelConfig must stay non-transparent with unset opacity")
	}
	if zero.clearColorSet {
		t.Fatal("zero PanelConfig must not mark a clear color as explicitly set")
	}

	trans := resolvePanelConfig(PanelConfig{Transparent: true})
	if !trans.transparent || trans.clearColor != style.Transparent {
		t.Fatalf("transparent PanelConfig clearColor = %+v, want style.Transparent", trans.clearColor)
	}
	if trans.clearColorSet {
		t.Fatal("transparent default clear color must not be marked explicitly set")
	}

	explicit := resolvePanelConfig(PanelConfig{Transparent: true, ClearColor: style.RGB(9, 9, 9)})
	if explicit.clearColor != style.RGB(9, 9, 9) || !explicit.clearColorSet {
		t.Fatal("explicit PanelConfig ClearColor must override the transparent default")
	}

	full := resolvePanelConfig(PanelConfig{
		Opacity: 0.5,
		MacOS:   MacOSWindowConfig{GPUDriver: MacOSGPUMetal},
		Windows: WindowsWindowConfig{CornerPreference: WindowsCornerDoNotRound},
		Linux:   LinuxWindowConfig{DisplayBackend: LinuxBackendX11},
	})
	if full.opacity != 0.5 || full.macos.GPUDriver != MacOSGPUMetal ||
		full.windows.CornerPreference != WindowsCornerDoNotRound || full.linux.DisplayBackend != LinuxBackendX11 {
		t.Fatal("PanelConfig opacity and per-OS configs must thread through")
	}
}

// TestWindowOptionTransparentDefaults verifies WithTransparent/WithOpacity and
// the per-OS config window options.
func TestWindowOptionTransparentDefaults(t *testing.T) {
	h := Window(WithTransparent(true)).(*windowHost)
	if !h.cfg.Transparent {
		t.Fatal("WithTransparent(true) must set Transparent")
	}
	if h.cfg.clearColor != style.Transparent {
		t.Fatalf("WithTransparent(true) default clearColor = %+v, want style.Transparent", h.cfg.clearColor)
	}
	if h.cfg.clearColorSet {
		t.Fatal("transparent default clear color must not be marked explicitly set")
	}

	h2 := Window(WithTransparent(true), WithClearColor(style.RGB(4, 5, 6))).(*windowHost)
	if h2.cfg.clearColor != style.RGB(4, 5, 6) || !h2.cfg.clearColorSet {
		t.Fatal("explicit WithClearColor must win over the transparent default")
	}

	h3 := Window(
		WithOpacity(0.25),
		WithMacOSConfig(MacOSWindowConfig{BackdropMaterial: MacOSBackdropHUDWindow}),
		WithWindowsConfig(WindowsWindowConfig{BackdropMaterial: WindowsBackdropAcrylic}),
		WithLinuxConfig(LinuxWindowConfig{WaylandDecoration: LinuxDecorNone}),
	).(*windowHost)
	if h3.cfg.WindowOptions.Opacity != 0.25 {
		t.Fatalf("WithOpacity = %v, want 0.25", h3.cfg.WindowOptions.Opacity)
	}
	if h3.cfg.MacOS.BackdropMaterial != MacOSBackdropHUDWindow ||
		h3.cfg.Windows.BackdropMaterial != WindowsBackdropAcrylic ||
		h3.cfg.Linux.WaylandDecoration != LinuxDecorNone {
		t.Fatal("per-OS config window options must thread through")
	}

	h4 := Window().(*windowHost)
	if h4.cfg.Transparent || h4.cfg.WindowOptions.Opacity != 0 {
		t.Fatal("default window host must stay opaque with unset opacity")
	}
}
