//go:build linux

package wayland

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// xdgEnv hands the desktop variables of env to the xdg package, which never
// reads the process environment itself.
func xdgEnv(env backend.Environment) xdg.Env {
	return xdg.Env{
		Home:           env.Home,
		ConfigHome:     env.XDGConfigHome,
		DataHome:       env.XDGDataHome,
		CacheHome:      env.XDGCacheHome,
		RuntimeDir:     env.XDGRuntimeDir,
		CurrentDesktop: env.XDGCurrentDesktop,
		GTKTheme:       env.GTKTheme,
	}
}
