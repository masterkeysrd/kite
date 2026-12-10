package host

import (
	"fmt"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

type metalSurfaceDriver struct{ *metal.Driver }

var _ SurfaceDriver = metalSurfaceDriver{}

func (d metalSurfaceDriver) OpenSurface(win platform.Window) (gpu.Surface, error) {
	return d.NewLayerSurface(win.SurfaceHandle(), WindowTransparentSurface(win))
}

type vulkanMetalSurfaceDriver struct{ *vulkan.Driver }

var _ SurfaceDriver = vulkanMetalSurfaceDriver{}

func (d vulkanMetalSurfaceDriver) OpenSurface(win platform.Window) (gpu.Surface, error) {
	return d.NewMetalLayerSurface(win.SurfaceHandle(), WindowTransparentSurface(win))
}

// NewDriver opens the GPU driver selected by rs for the first window.
func NewDriver(firstWin platform.Window, rs DriverSettings) (SurfaceDriver, error) {
	name := rs.Driver.String()
	if rs.Driver == platform.GPUDriverAuto {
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
		drv, err := vulkan.NewMetalLayerDriver(
			firstWin.SurfaceHandle(),
			vulkan.WithValidation(rs.Validation),
		)
		if err != nil {
			return nil, err
		}
		return vulkanMetalSurfaceDriver{drv}, nil
	default:
		return nil, fmt.Errorf(
			"gfx: unsupported GPU driver %q on macOS (want metal or vulkan)",
			name,
		)
	}
}
