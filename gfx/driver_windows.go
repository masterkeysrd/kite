//go:build windows

package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/d3d11"
)

func newWindowDriver(win platform.Window) (Driver, error) {
	return d3d11.NewHWNDDriver(win.SurfaceHandle())
}
