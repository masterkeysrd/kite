//go:build js && wasm

package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/webgl"
)

func newWindowDriver(win platform.Window) (Driver, error) {
	return webgl.NewWindowDriver(win.SurfaceHandle())
}
