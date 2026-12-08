package gfx

import (
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

const driverEnvVar = "KITE_GFX_DRIVER"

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

func newDriver(firstWin platform.Window, _ bool) (surfaceDriver, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(driverEnvVar))) {
	case "", "metal":
		drv, err := metal.NewDriver()
		if err != nil {
			return nil, err
		}
		return metalSurfaceDriver{drv}, nil
	case "vulkan":
		drv, err := vulkan.NewMetalLayerDriver(firstWin.SurfaceHandle())
		if err != nil {
			return nil, err
		}
		return vulkanMetalSurfaceDriver{drv}, nil
	default:
		return nil, fmt.Errorf("gfx: unknown %s %q (want metal or vulkan)", driverEnvVar, os.Getenv(driverEnvVar))
	}
}
