//go:build !darwin && !linux && !windows && !(js && wasm)

package gfx

import "github.com/masterkeysrd/kite/internal/gfx/platform"

func newDriver(platform.Window, bool) (surfaceDriver, error) {
	return nil, ErrUnsupportedPlatform
}
