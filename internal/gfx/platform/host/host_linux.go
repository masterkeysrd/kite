//go:build linux

package host

import (
	"errors"
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/wayland"
	"github.com/masterkeysrd/kite/internal/gfx/platform/x11"
)

func openApp(opts platform.AppOptions) (platform.App, error) {
	return selectLinuxApp(
		opts,
		linuxEnv{
			backend:        backendName(opts.DisplayBackend),
			waylandDisplay: opts.Env.WaylandDisplay,
			x11Display:     opts.Env.Display,
		},
		wayland.OpenApp,
		x11.OpenApp,
	)
}

type appOpener func(platform.AppOptions) (platform.App, error)

func selectLinuxApp(
	opts platform.AppOptions,
	env linuxEnv,
	openWayland appOpener,
	openX11 appOpener,
) (platform.App, error) {
	switch strings.ToLower(strings.TrimSpace(env.backend)) {
	case "":
		// Auto-detect below.
	case Wayland:
		return openWayland(opts)
	case X11:
		return openX11(opts)
	default:
		return nil, fmt.Errorf("gfx/platform: unknown %s %q (want wayland or x11)", linuxBackendEnvVar, env.backend)
	}

	if env.waylandDisplay != "" {
		app, wlErr := openWayland(opts)
		if wlErr == nil {
			return app, nil
		}
		if env.x11Display != "" {
			app, x11Err := openX11(opts)
			if x11Err == nil {
				return app, nil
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

func openWindow(opts platform.WindowOptions) (platform.Window, error) {
	return selectLinuxWindow(
		opts,
		linuxEnv{
			waylandDisplay: opts.Env.WaylandDisplay,
			x11Display:     opts.Env.Display,
		},
		wayland.OpenWindow,
		x11.OpenWindow,
	)
}

// DefaultTraits returns the platform behavioural conventions for the running
// Linux desktop session.
func DefaultTraits() platform.Traits {
	return traitsFor(CaptureEnvironment())
}

func traitsFor(env Environment) platform.Traits {
	return traitsForLinuxDesktop(env.XDGCurrentDesktop)
}

func supportedDrivers() []platform.GPUDriver {
	return []platform.GPUDriver{platform.GPUDriverVulkan}
}
