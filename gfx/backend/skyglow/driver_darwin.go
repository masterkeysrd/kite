package skyglow

import (
	"fmt"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

func metalLayerOf(win backend.Window) (uintptr, error) {
	ns, err := present.NativeSurface(win)
	if err != nil {
		return 0, err
	}
	layer, ok := ns.(handle.MetalLayer)
	if !ok {
		return 0, fmt.Errorf("gfx: window surface %T is not a Metal layer", ns)
	}
	return layer.Layer, nil
}

// openGPU opens the GPU driver selected by opts and returns it with the
// function that opens one drawing surface per window.
func openGPU(
	opts backend.GPUOptions,
) (gpu.Driver, func(backend.Window) (gpu.Surface, error), error) {
	name := opts.Driver.String()
	if opts.Driver == backend.GPUDriverAuto {
		name = "metal"
	}
	switch name {
	case "metal":
		drv, err := metal.NewDriver()
		if err != nil {
			return nil, nil, err
		}
		open := func(win backend.Window) (gpu.Surface, error) {
			layer, err := metalLayerOf(win)
			if err != nil {
				return nil, err
			}
			surf, err := drv.NewLayerSurface(layer, present.WindowHasAlpha(win))
			if err != nil {
				return nil, err
			}
			return surf, nil
		}
		return drv, open, nil
	case "vulkan":
		drv, err := newVulkanMetalDriver(opts.Validation)
		if err != nil {
			return nil, nil, err
		}
		open := func(win backend.Window) (gpu.Surface, error) {
			layer, err := metalLayerOf(win)
			if err != nil {
				return nil, err
			}
			surf, err := drv.NewMetalLayerSurface(layer, present.WindowHasAlpha(win))
			if err != nil {
				return nil, err
			}
			return surf, nil
		}
		return drv, open, nil
	default:
		return nil, nil, fmt.Errorf(
			"gfx: unsupported GPU driver %q on macOS (want metal or vulkan)",
			name,
		)
	}
}

func newVulkanMetalDriver(validation bool) (*vulkan.Driver, error) {
	defer foundation.LockThreadWithPool()()
	probe := mtl.NewLayer()
	if probe.IsNil() {
		return nil, fmt.Errorf("gfx: CAMetalLayer unavailable for the Vulkan probe surface")
	}
	defer probe.Release()
	return vulkan.NewMetalLayerDriver(probe.Ptr(), vulkan.WithValidation(validation))
}
