package backend

// Environment is a snapshot of every process environment variable the native
// backend consults, captured once by the backend when it is created. Platform
// code receives it through [WindowOptions.Env] instead of reading the process
// environment, so tests can supply a literal value.
//
// The KITE_* fields are diagnostic overrides; the remaining fields are
// operating-system detection inputs, not configuration.
type Environment struct {
	// KiteBackend is KITE_GFX_BACKEND (wayland or x11).
	KiteBackend string
	// KiteDriver is KITE_GFX_DRIVER (metal, vulkan, d3d11 or webgl).
	KiteDriver string
	// KiteWaylandDecor is KITE_WAYLAND_DECOR (ssd, libdecor, builtin or none).
	KiteWaylandDecor string
	// KiteVulkanValidation is KITE_VULKAN_VALIDATION.
	KiteVulkanValidation string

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
