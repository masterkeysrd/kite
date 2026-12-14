package skyglow

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/win32"
)

func openApp(opts appOptions) (platform.Platform, error) {
	s := new(win32.System)
	return s, s.Start(opts.StartOptions)
}

func traitsFor(backend.Environment) backend.Traits { return traitsForWindows() }

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverD3D11}
}
