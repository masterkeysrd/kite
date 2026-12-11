//go:build !darwin && !linux && !windows && !(js && wasm)

package host

import "github.com/masterkeysrd/kite/gfx/backend"

func openApp(backend.AppOptions) (backend.App, error) {
	return nil, ErrUnsupportedPlatform
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() backend.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) backend.Traits {
	return traitsForUnknown()
}

func supportedDrivers() []backend.GPUDriver { return nil }
