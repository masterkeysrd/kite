package gfx

import (
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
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

// gpuDriverPreference reports the window's MacOSWindowConfig GPU driver
// override. Windows without a preference report MacOSGPUAuto.
func gpuDriverPreference(win platform.Window) contract.MacOSGPUDriver {
	if pref, ok := win.(interface {
		GPUDriverPreference() contract.MacOSGPUDriver
	}); ok {
		return pref.GPUDriverPreference()
	}
	return contract.MacOSGPUAuto
}

// driverNameFromPreference maps a MacOSWindowConfig GPU driver override onto
// the same names accepted by KITE_GFX_DRIVER. MacOSGPUAuto defaults to Metal.
func driverNameFromPreference(pref contract.MacOSGPUDriver) string {
	switch pref {
	case contract.MacOSGPUVulkan:
		return "vulkan"
	default:
		return "metal"
	}
}

func newDriver(firstWin platform.Window, _ bool) (surfaceDriver, error) {
	env := strings.ToLower(strings.TrimSpace(os.Getenv(driverEnvVar)))
	if env == "" {
		// KITE_GFX_DRIVER unset: honor the window's MacOSWindowConfig override.
		env = driverNameFromPreference(gpuDriverPreference(firstWin))
	}
	switch env {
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
