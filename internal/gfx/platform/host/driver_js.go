//go:build js && wasm

package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/webgl"
)

type webglSurfaceDriver struct {
	*webgl.Driver
	firstWin platform.Window
}

var _ SurfaceDriver = webglSurfaceDriver{}

func (d webglSurfaceDriver) OpenSurface(win platform.Window) (gpu.Surface, error) {
	if win == d.firstWin {
		return d.Driver, nil
	}
	return webgl.NewWindowDriver(win.SurfaceHandle())
}

// NewDriver opens the GPU driver for the first window.
func NewDriver(firstWin platform.Window, _ DriverSettings) (SurfaceDriver, error) {
	drv, err := webgl.NewWindowDriver(firstWin.SurfaceHandle())
	if err != nil {
		return nil, err
	}
	return webglSurfaceDriver{Driver: drv, firstWin: firstWin}, nil
}
