//go:build windows

package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/internal/gpu/d3d11"
)

func newWindowDriver(win platform.Window) (Driver, error) {
	transparent := false
	if ts, ok := win.(contract.TransparentSurfaceTarget); ok {
		transparent = ts.TransparentSurface()
	}
	return d3d11.NewHWNDDriverWithOptions(win.SurfaceHandle(), transparent)
}
