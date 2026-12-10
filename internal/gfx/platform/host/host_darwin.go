//go:build darwin

package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"
)

func openWindow(opts platform.WindowOptions) (platform.Window, error) {
	return cocoa.OpenWindow(opts)
}

func openApp(opts platform.AppOptions) (platform.App, error) {
	return cocoa.OpenApp(opts)
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() platform.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) platform.Traits {
	return traitsForDarwin()
}

func supportedDrivers() []platform.GPUDriver {
	return []platform.GPUDriver{platform.GPUDriverMetal, platform.GPUDriverVulkan}
}
