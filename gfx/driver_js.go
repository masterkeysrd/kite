//go:build js && wasm

package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/webgl"
)

type webglSurfaceDriver struct {
	*webgl.Driver
	firstWin platform.Window
}

var _ surfaceDriver = webglSurfaceDriver{}

func (d webglSurfaceDriver) OpenSurface(win platform.Window) (Surface, error) {
	if win == d.firstWin {
		return d.Driver, nil
	}
	return webgl.NewWindowDriver(win.SurfaceHandle())
}

func newDriver(firstWin platform.Window, _ bool, _ rendererSettings) (surfaceDriver, error) {
	drv, err := webgl.NewWindowDriver(firstWin.SurfaceHandle())
	if err != nil {
		return nil, err
	}
	return webglSurfaceDriver{Driver: drv, firstWin: firstWin}, nil
}
