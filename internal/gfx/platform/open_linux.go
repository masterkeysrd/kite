//go:build linux

package platform

import (
	"os"

	"github.com/masterkeysrd/kite/internal/gfx/platform/wayland"
	"github.com/masterkeysrd/kite/internal/gfx/platform/x11"
)

func openWindow(opts WindowOptions) (Window, error) {
	return selectLinuxWindow(
		opts,
		linuxEnv{
			backend:        os.Getenv(linuxBackendEnvVar),
			waylandDisplay: os.Getenv("WAYLAND_DISPLAY"),
			x11Display:     os.Getenv("DISPLAY"),
		},
		wayland.OpenWindow,
		x11.OpenWindow,
	)
}
