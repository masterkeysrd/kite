//go:build !darwin && !linux && !windows && !(js && wasm)

package host

import "github.com/masterkeysrd/kite/internal/gfx/platform"

// NewDriver reports [ErrUnsupportedPlatform]: no GPU driver exists for this
// OS.
func NewDriver(platform.Window, DriverSettings) (SurfaceDriver, error) {
	return nil, ErrUnsupportedPlatform
}
