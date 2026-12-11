//go:build darwin

package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"
)

func openApp(opts backend.AppOptions) (backend.App, error) {
	return cocoa.OpenApp(opts)
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() backend.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) backend.Traits {
	return traitsForDarwin()
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverMetal, backend.GPUDriverVulkan}
}
