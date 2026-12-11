package platform

import "github.com/masterkeysrd/kite/internal/xdg"

// Environment is a snapshot of every process environment variable the GFX
// stack consults, captured once by host.CaptureEnvironment. Backends receive
// it through [WindowOptions.Env] and [AppOptions.Env] instead of reading the
// process environment, so tests can supply a literal value.
//
// The KITE_* fields are diagnostic overrides; the remaining fields are
// operating-system detection inputs, not configuration. [Environment.XDG]
// hands the desktop ones to the xdg package, which never reads the process
// environment itself.
type Environment struct {
	// KiteBackend is KITE_GFX_BACKEND (wayland or x11).
	KiteBackend string
	// KiteDriver is KITE_GFX_DRIVER (metal, vulkan, d3d11 or webgl).
	KiteDriver string
	// KiteRasterizer is KITE_GFX_RASTERIZER (native or go).
	KiteRasterizer string
	// KiteWaylandDecor is KITE_WAYLAND_DECOR (ssd, libdecor, builtin or none).
	KiteWaylandDecor string
	// KiteVulkanValidation is KITE_VULKAN_VALIDATION.
	KiteVulkanValidation string
	// KiteDebug is KITE_GFX_DEBUG.
	KiteDebug string

	// Display is DISPLAY (X11 display name).
	Display string
	// WaylandDisplay is WAYLAND_DISPLAY.
	WaylandDisplay string
	// GTKTheme is GTK_THEME.
	GTKTheme string
	// GDKScale is GDK_SCALE.
	GDKScale string
	// QTScaleFactor is QT_SCALE_FACTOR.
	QTScaleFactor string
	// LibdecorPluginDir is LIBDECOR_PLUGIN_DIR.
	LibdecorPluginDir string
	// XDGCurrentDesktop is XDG_CURRENT_DESKTOP.
	XDGCurrentDesktop string
	// Home is HOME, the user's home directory.
	Home string
	// XDGConfigHome is XDG_CONFIG_HOME.
	XDGConfigHome string
	// XDGDataHome is XDG_DATA_HOME.
	XDGDataHome string
	// XDGCacheHome is XDG_CACHE_HOME.
	XDGCacheHome string
	// XDGRuntimeDir is XDG_RUNTIME_DIR.
	XDGRuntimeDir string
}

// XDG returns the variables the xdg package consults, for code that talks to
// the Linux desktop on behalf of a backend.
func (e Environment) XDG() xdg.Env {
	return xdg.Env{
		Home:           e.Home,
		ConfigHome:     e.XDGConfigHome,
		DataHome:       e.XDGDataHome,
		CacheHome:      e.XDGCacheHome,
		RuntimeDir:     e.XDGRuntimeDir,
		CurrentDesktop: e.XDGCurrentDesktop,
		GTKTheme:       e.GTKTheme,
	}
}

// GPUDriver selects the GPU driver an app renders with. The zero value
// [GPUDriverAuto] lets the platform pick its default.
type GPUDriver uint8

const (
	// GPUDriverAuto selects the platform default driver.
	GPUDriverAuto GPUDriver = iota
	// GPUDriverMetal selects Metal (macOS).
	GPUDriverMetal
	// GPUDriverVulkan selects Vulkan (macOS via MoltenVK-style layers, Linux).
	GPUDriverVulkan
	// GPUDriverD3D11 selects Direct3D 11 (Windows).
	GPUDriverD3D11
	// GPUDriverWebGL selects WebGL2 (js/wasm).
	GPUDriverWebGL
)

// String returns the lowercase driver name accepted by KITE_GFX_DRIVER.
func (d GPUDriver) String() string {
	switch d {
	case GPUDriverAuto:
		return "auto"
	case GPUDriverMetal:
		return "metal"
	case GPUDriverVulkan:
		return "vulkan"
	case GPUDriverD3D11:
		return "d3d11"
	case GPUDriverWebGL:
		return "webgl"
	default:
		return "invalid"
	}
}

// Rasterizer selects the glyph rasterizer. The zero value [RasterizerAuto]
// prefers the OS-native rasterizer with a pure-Go fallback.
type Rasterizer uint8

const (
	// RasterizerAuto prefers the native rasterizer where available.
	RasterizerAuto Rasterizer = iota
	// RasterizerNative forces the OS-native glyph rasterizer.
	RasterizerNative
	// RasterizerGo forces the pure-Go glyph rasterizer.
	RasterizerGo
)

// String returns the lowercase rasterizer name accepted by
// KITE_GFX_RASTERIZER.
func (r Rasterizer) String() string {
	switch r {
	case RasterizerAuto:
		return "auto"
	case RasterizerNative:
		return "native"
	case RasterizerGo:
		return "go"
	default:
		return "invalid"
	}
}

// Toggle is a tri-state switch whose zero value [ToggleAuto] lets the
// environment decide. [ToggleOn] and [ToggleOff] are explicit and cannot be
// overridden by an environment variable.
type Toggle uint8

const (
	// ToggleAuto defers to the environment, then to the default (off).
	ToggleAuto Toggle = iota
	// ToggleOn enables the feature.
	ToggleOn
	// ToggleOff disables the feature.
	ToggleOff
)

// String returns "auto", "on" or "off".
func (t Toggle) String() string {
	switch t {
	case ToggleAuto:
		return "auto"
	case ToggleOn:
		return "on"
	case ToggleOff:
		return "off"
	default:
		return "invalid"
	}
}
