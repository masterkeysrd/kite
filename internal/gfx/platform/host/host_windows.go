//go:build windows

package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/win32"
)

func openApp(opts platform.AppOptions) (platform.App, error) {
	return win32.OpenApp(opts)
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() platform.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) platform.Traits {
	return traitsForWindows()
}

func supportedDrivers() []platform.GPUDriver {
	return []platform.GPUDriver{platform.GPUDriverD3D11}
}
