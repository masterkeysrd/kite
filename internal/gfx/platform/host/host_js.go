//go:build js && wasm

package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/web"
)

func openApp(opts backend.AppOptions) (backend.App, error) {
	return web.OpenApp(opts)
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() backend.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) backend.Traits {
	return traitsForJS()
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverWebGL}
}
