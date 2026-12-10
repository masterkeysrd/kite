package gfx

import (
	"fmt"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

type metalSurfaceDriver struct{ *metal.Driver }

var _ surfaceDriver = metalSurfaceDriver{}

func (d metalSurfaceDriver) OpenSurface(win platform.Window) (Surface, error) {
	return d.NewLayerSurface(win.SurfaceHandle(), windowTransparentSurface(win))
}

type vulkanMetalSurfaceDriver struct{ *vulkan.Driver }

var _ surfaceDriver = vulkanMetalSurfaceDriver{}

func (d vulkanMetalSurfaceDriver) OpenSurface(win platform.Window) (Surface, error) {
	return d.NewMetalLayerSurface(win.SurfaceHandle(), windowTransparentSurface(win))
}

func newDriver(firstWin platform.Window, rs rendererSettings) (surfaceDriver, error) {
	name := rs.driver.String()
	if rs.driver == platform.GPUDriverAuto {
		name = "metal"
	}
	switch name {
	case "metal":
		drv, err := metal.NewDriver()
		if err != nil {
			return nil, err
		}
		return metalSurfaceDriver{drv}, nil
	case "vulkan":
		drv, err := vulkan.NewMetalLayerDriver(firstWin.SurfaceHandle(), vulkan.WithValidation(rs.validation))
		if err != nil {
			return nil, err
		}
		return vulkanMetalSurfaceDriver{drv}, nil
	default:
		return nil, fmt.Errorf("gfx: unsupported GPU driver %q on macOS (want metal or vulkan)", name)
	}
}
