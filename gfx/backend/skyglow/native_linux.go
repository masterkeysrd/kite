//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package skyglow

import (
	"errors"
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/wayland"
	"github.com/masterkeysrd/kite/internal/gfx/platform/x11"
	"github.com/masterkeysrd/kite/internal/xdg"
)

func openApp(opts appOptions) (platform.WindowSystem, error) {
	wl := &wayland.System{Env: opts.Env}
	x := &x11.System{Env: opts.Env}
	switch opts.DisplayBackend {
	case backend.LinuxBackendWayland:
		return wl, wl.Start(opts.StartOptions)
	case backend.LinuxBackendX11:
		return x, x.Start(opts.StartOptions)
	case backend.LinuxBackendAuto:
	default:
		return nil, fmt.Errorf("skyglow: unknown %s %v", linuxBackendEnvVar, opts.DisplayBackend)
	}
	if opts.Env.WaylandDisplay != "" {
		err := wl.Start(opts.StartOptions)
		if err == nil {
			return wl, nil
		}
		if opts.Env.Display == "" {
			return nil, err
		}
		if fallback := x.Start(opts.StartOptions); fallback != nil {
			return nil, fmt.Errorf("skyglow: wayland failed (%w); x11 fallback failed (%v)",
				err, fallback)
		}
		return x, nil
	}
	if opts.Env.Display != "" {
		return x, x.Start(opts.StartOptions)
	}
	return nil, errors.New("skyglow: neither WAYLAND_DISPLAY nor DISPLAY is set")
}

func systemDoubleClickInterval() time.Duration { return xdg.DoubleClickInterval() }

func traitsFor(env backend.Environment) backend.Traits {
	t := traitsForLinuxDesktop(env.XDGCurrentDesktop)
	t.DoubleClickInterval = systemDoubleClickInterval()
	t.ContextMenuTiming = backend.ContextMenuOnPress

	return t
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverVulkan}
}
