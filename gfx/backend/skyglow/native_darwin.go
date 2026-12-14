package skyglow

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"
)

func openApp(opts appOptions) (platform.Platform, error) {
	s := new(cocoa.System)
	return s, s.Start(opts.StartOptions)
}

func traitsFor(backend.Environment) backend.Traits { return traitsForDarwin() }

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverMetal, backend.GPUDriverVulkan}
}
