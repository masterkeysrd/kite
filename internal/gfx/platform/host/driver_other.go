//go:build !darwin && !linux && !windows && !(js && wasm)

package host

import "github.com/masterkeysrd/kite/gfx/backend"

// NewDriver reports [ErrUnsupportedPlatform]: no GPU driver exists for this
// OS.
func NewDriver(backend.Window, DriverSettings) (SurfaceDriver, error) {
	return nil, ErrUnsupportedPlatform
}
