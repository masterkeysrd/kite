//go:build !darwin && !linux && !windows && !(js && wasm)

package host

import "github.com/masterkeysrd/kite/internal/gfx/platform"

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() platform.Traits {
	return traitsForUnknown()
}
