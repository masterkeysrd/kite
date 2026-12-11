//go:build linux

package tray

import (
	"os"

	coretray "github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/linux/sni"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// desktopEnv captures the environment the tray's theme detection reads. This
// package is a standalone entry point that never goes through a GFX host, so
// it captures its own.
func desktopEnv() xdg.Env {
	home, _ := os.UserHomeDir()
	return xdg.Env{
		Home:           home,
		ConfigHome:     os.Getenv("XDG_CONFIG_HOME"),
		DataHome:       os.Getenv("XDG_DATA_HOME"),
		CacheHome:      os.Getenv("XDG_CACHE_HOME"),
		RuntimeDir:     os.Getenv("XDG_RUNTIME_DIR"),
		CurrentDesktop: os.Getenv("XDG_CURRENT_DESKTOP"),
		GTKTheme:       os.Getenv("GTK_THEME"),
	}
}

func newNative() (coretray.Tray, error) {
	item, err := sni.New(desktopEnv())
	if err != nil {
		return nil, err
	}
	return item, nil
}
