//go:build !darwin && !linux && !windows && !(js && wasm)

package gfx

import "github.com/masterkeysrd/kite/internal/gfx/platform"

func newWindowDriver(platform.Window) (Driver, error) {
	return nil, ErrUnsupportedPlatform
}
