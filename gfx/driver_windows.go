//go:build windows

package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/d3d11"
)

type d3d11SurfaceDriver struct{ *d3d11.Driver }

var _ surfaceDriver = d3d11SurfaceDriver{}

func (d d3d11SurfaceDriver) OpenSurface(win platform.Window) (Surface, error) {
	surf, err := d.NewHWNDSurface(win.SurfaceHandle(), windowTransparentSurface(win))
	if err != nil {
		return nil, err
	}
	surf.SetSyncInterval(0)
	return surf, nil
}

func newDriver(_ platform.Window, _ rendererSettings) (surfaceDriver, error) {
	drv, err := d3d11.NewDriver()
	if err != nil {
		return nil, err
	}
	return d3d11SurfaceDriver{Driver: drv}, nil
}
