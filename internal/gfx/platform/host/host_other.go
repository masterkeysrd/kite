//go:build !darwin && !windows && !(js && wasm) && !(linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64))

package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
)

func openApp(backend.AppOptions, *renderer) (platformApp, error) {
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
