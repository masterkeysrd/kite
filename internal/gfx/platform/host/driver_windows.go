//go:build windows

package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/d3d11"
)

type d3d11SurfaceDriver struct{ *d3d11.Driver }

var _ SurfaceDriver = d3d11SurfaceDriver{}

func (d d3d11SurfaceDriver) OpenSurface(win platform.Window) (gpu.Surface, error) {
	surf, err := d.NewHWNDSurface(win.SurfaceHandle(), WindowTransparentSurface(win))
	if err != nil {
		return nil, err
	}
	surf.SetSyncInterval(0)
	return surf, nil
}

// NewDriver opens the GPU driver for the first window.
func NewDriver(_ platform.Window, _ DriverSettings) (SurfaceDriver, error) {
	drv, err := d3d11.NewDriver()
	if err != nil {
		return nil, err
	}
	return d3d11SurfaceDriver{Driver: drv}, nil
}
