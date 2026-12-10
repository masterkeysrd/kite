//go:build js && wasm

package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/web"
)

func openWindow(opts platform.WindowOptions) (platform.Window, error) {
	return web.OpenWindow(opts)
}

func openApp(opts platform.AppOptions) (platform.App, error) {
	return web.OpenApp(opts)
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() platform.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) platform.Traits {
	return traitsForJS()
}

func supportedDrivers() []platform.GPUDriver {
	return []platform.GPUDriver{platform.GPUDriverWebGL}
}
