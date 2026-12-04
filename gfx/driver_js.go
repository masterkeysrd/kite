//go:build js && wasm

package gfx

import "github.com/masterkeysrd/kite/internal/gpu/webgl"

func newWindowDriver(handle uintptr) (Driver, error) {
	return webgl.NewWindowDriver(handle)
}
