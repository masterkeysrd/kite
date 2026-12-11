package skyglow

import (
	"os"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// captureEnvironment reads every environment variable the native backend
// consults from the process environment. It is the only place skyglow reads
// the process environment.
func captureEnvironment() backend.Environment {
	return backend.Environment{
		KiteBackend:          os.Getenv("KITE_GFX_BACKEND"),
		KiteDriver:           os.Getenv("KITE_GFX_DRIVER"),
		KiteWaylandDecor:     os.Getenv("KITE_WAYLAND_DECOR"),
		KiteVulkanValidation: os.Getenv("KITE_VULKAN_VALIDATION"),
		Display:              os.Getenv("DISPLAY"),
		WaylandDisplay:       os.Getenv("WAYLAND_DISPLAY"),
		GTKTheme:             os.Getenv("GTK_THEME"),
		GDKScale:             os.Getenv("GDK_SCALE"),
		QTScaleFactor:        os.Getenv("QT_SCALE_FACTOR"),
		LibdecorPluginDir:    os.Getenv("LIBDECOR_PLUGIN_DIR"),
		XDGCurrentDesktop:    os.Getenv("XDG_CURRENT_DESKTOP"),
		Home:                 homeDir(),
		XDGConfigHome:        os.Getenv("XDG_CONFIG_HOME"),
		XDGDataHome:          os.Getenv("XDG_DATA_HOME"),
		XDGCacheHome:         os.Getenv("XDG_CACHE_HOME"),
		XDGRuntimeDir:        os.Getenv("XDG_RUNTIME_DIR"),
	}
}

// homeDir returns the user's home directory as the operating system reports
// it, or "" when it has none.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
