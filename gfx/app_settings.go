package gfx

import (
	"os"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/internal/gfx/text"
)

// GPUDriver selects the GPU driver an app renders with. The zero value
// [GPUDriverAuto] lets the platform pick, and then lets the KITE_GFX_DRIVER
// environment variable override that choice.
type GPUDriver = platform.GPUDriver

// Supported [GPUDriver] values.
const (
	// GPUDriverAuto uses the platform default driver (Metal on macOS, Vulkan
	// on Linux, Direct3D 11 on Windows, WebGL2 in browsers) unless
	// KITE_GFX_DRIVER names another supported driver.
	GPUDriverAuto = platform.GPUDriverAuto
	// GPUDriverMetal renders with Metal. Available on macOS only.
	GPUDriverMetal = platform.GPUDriverMetal
	// GPUDriverVulkan renders with Vulkan. Available on macOS and Linux.
	GPUDriverVulkan = platform.GPUDriverVulkan
	// GPUDriverD3D11 renders with Direct3D 11. Available on Windows only.
	GPUDriverD3D11 = platform.GPUDriverD3D11
	// GPUDriverWebGL renders with WebGL2. Available in browsers (js/wasm) only.
	GPUDriverWebGL = platform.GPUDriverWebGL
)

// Rasterizer selects the glyph rasterizer. The zero value [RasterizerAuto]
// prefers the OS-native rasterizer, and lets KITE_GFX_RASTERIZER override that
// choice. The rasterizer is process-wide: the last app created wins.
type Rasterizer = platform.Rasterizer

// Supported [Rasterizer] values.
const (
	// RasterizerAuto uses the OS-native rasterizer (CoreText, DirectWrite or
	// FreeType) and falls back to pure Go when it is unavailable, unless
	// KITE_GFX_RASTERIZER selects one explicitly.
	RasterizerAuto = platform.RasterizerAuto
	// RasterizerNative forces the OS-native glyph rasterizer.
	RasterizerNative = platform.RasterizerNative
	// RasterizerGo forces the pure-Go glyph rasterizer, which renders
	// identically on every OS.
	RasterizerGo = platform.RasterizerGo
)

// Toggle is a tri-state switch. The zero value [ToggleAuto] lets the
// environment decide; [ToggleOn] and [ToggleOff] are explicit and cannot be
// overridden by an environment variable.
type Toggle = platform.Toggle

// Supported [Toggle] values.
const (
	// ToggleAuto defers to the matching environment variable and is off
	// when that variable is unset.
	ToggleAuto = platform.ToggleAuto
	// ToggleOn enables the feature regardless of the environment.
	ToggleOn = platform.ToggleOn
	// ToggleOff disables the feature regardless of the environment.
	ToggleOff = platform.ToggleOff
)

// RendererConfig selects the GPU driver and glyph rasterizer for an app.
type RendererConfig struct {
	// Driver selects the GPU driver. Auto lets KITE_GFX_DRIVER or the
	// platform default decide.
	Driver GPUDriver
	// Rasterizer selects the glyph rasterizer. Unlike Driver, it applies to
	// the whole process, not to this app: the rasterizer is a single global
	// shared by every app, so when several apps are created in one process
	// the last one created wins. Auto lets KITE_GFX_RASTERIZER or the
	// platform default decide.
	Rasterizer Rasterizer
}

// DiagnosticsConfig holds debugging switches for an app.
type DiagnosticsConfig struct {
	// GPUValidation enables GPU API validation layers (Vulkan). Auto defers
	// to KITE_VULKAN_VALIDATION.
	GPUValidation Toggle
	// Profiler is reserved for a future profiler and currently has no effect.
	Profiler Toggle
	// Debug prints the resolved app configuration and warnings to stderr at
	// startup. Auto defers to KITE_GFX_DEBUG.
	Debug Toggle
}

// LinuxAppConfig holds app-level Linux settings. Per-window values in
// [LinuxWindowConfig] take precedence.
type LinuxAppConfig struct {
	// DisplayBackend selects Wayland or X11. Auto defers to
	// KITE_GFX_BACKEND, then auto-detects.
	DisplayBackend LinuxDisplayBackend
	// WaylandDecoration selects the Wayland decoration tier. Auto defers to
	// KITE_WAYLAND_DECOR, then the platform default.
	WaylandDecoration LinuxWaylandDecoration
}

// ResolvedConfig is the app-level configuration after merging the explicit
// [AppConfig] fields, the KITE_* environment variables and auto-detection.
// Every setting records its source: option, env or auto.
type ResolvedConfig = host.AppResolved

func (c AppConfig) hostConfig() host.Config {
	return host.Config{
		Renderer: host.RendererConfig{Driver: c.Renderer.Driver, Rasterizer: c.Renderer.Rasterizer},
		Diagnostics: host.DiagnosticsConfig{
			GPUValidation: c.Diagnostics.GPUValidation,
			Profiler:      c.Diagnostics.Profiler,
			Debug:         c.Diagnostics.Debug,
		},
		Linux: host.LinuxConfig{
			DisplayBackend:    c.Linux.DisplayBackend,
			WaylandDecoration: c.Linux.WaylandDecoration,
		},
	}
}

func openHost(cfg AppConfig, b *host.Backend) (*host.Host, error) {
	var h *host.Host
	var err error
	if b != nil {
		h, err = host.OpenBackend(cfg.hostConfig(), b)
	} else {
		h, err = host.Open(cfg.hostConfig())
	}
	if err != nil {
		return nil, err
	}
	applyRasterizer(h.Resolved().Rasterizer.Value)
	h.SetDebugOutput(os.Stderr)
	return h, nil
}

// applyRasterizer installs r as the glyph rasterizer. [text.SetRasterizer]
// is process-wide, so the rasterizer of the last app created wins.
func applyRasterizer(r Rasterizer) {
	switch r {
	case RasterizerNative:
		text.SetRasterizer(text.RasterizerNative)
	case RasterizerGo:
		text.SetRasterizer(text.RasterizerGo)
	default:
		text.SetRasterizer(text.RasterizerAuto)
	}
}

type rendererSettings struct {
	driver     GPUDriver
	validation bool
}

func rendererSettingsOf(h *host.Host) rendererSettings {
	if h == nil {
		return rendererSettings{}
	}
	r := h.Resolved()
	return rendererSettings{driver: r.Driver.Value, validation: r.GPUValidation.Value}
}
