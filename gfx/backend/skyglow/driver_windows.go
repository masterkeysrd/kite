//go:build windows

package skyglow

import (
	"fmt"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/d3d11"
)

// openGPU opens the Direct3D 11 driver and returns it with the function that
// opens one drawing surface per window.
func openGPU(
	_ backend.GPUOptions,
) (gpu.Driver, func(backend.Window) (gpu.Surface, error), error) {
	drv, err := d3d11.NewDriver()
	if err != nil {
		return nil, nil, err
	}
	open := func(win backend.Window) (gpu.Surface, error) {
		ns, err := present.NativeSurface(win)
		if err != nil {
			return nil, err
		}
		hwnd, ok := ns.(handle.HWND)
		if !ok {
			return nil, fmt.Errorf("gfx: window surface %T is not an HWND", ns)
		}
		surf, err := drv.NewHWNDSurface(hwnd.Window, present.WindowHasAlpha(win))
		if err != nil {
			return nil, err
		}
		surf.SetSyncInterval(0)
		return surf, nil
	}
	return drv, open, nil
}
