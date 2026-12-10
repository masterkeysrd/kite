package host

import (
	"errors"
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

const (
	Wayland = "wayland"
	X11     = "x11"
)

const linuxBackendEnvVar = "KITE_GFX_BACKEND"

type linuxEnv struct {
	backend        string
	waylandDisplay string
	x11Display     string
}

type windowOpener func(platform.WindowOptions) (platform.Window, error)

func selectLinuxWindow(
	opts platform.WindowOptions,
	env linuxEnv,
	openWayland windowOpener,
	openX11 windowOpener,
) (platform.Window, error) {
	switch strings.ToLower(strings.TrimSpace(env.backend)) {
	case "":
		// KITE_GFX_BACKEND unset: honor the typed Go config, then auto-detect.
		switch opts.Linux.DisplayBackend {
		case platform.LinuxBackendWayland:
			return openWayland(opts)
		case platform.LinuxBackendX11:
			return openX11(opts)
		}
	case Wayland:
		return openWayland(opts)
	case X11:
		return openX11(opts)
	default:
		return nil, fmt.Errorf("gfx/platform: unknown %s %q (want wayland or x11)", linuxBackendEnvVar, env.backend)
	}

	if env.waylandDisplay != "" {
		win, wlErr := openWayland(opts)
		if wlErr == nil {
			return win, nil
		}
		if env.x11Display != "" {
			win, x11Err := openX11(opts)
			if x11Err == nil {
				return win, nil
			}
			return nil, fmt.Errorf("gfx/platform: wayland failed (%w); x11 fallback failed (%v)", wlErr, x11Err)
		}
		return nil, wlErr
	}

	if env.x11Display != "" {
		return openX11(opts)
	}

	return nil, errors.New("gfx/platform: neither WAYLAND_DISPLAY nor DISPLAY is set")
}
