//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package skyglow

import (
	"errors"
	"fmt"
	"sync"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

var errNoWindowSurface = errors.New("vulkan: no window surface opened yet")

// vulkanDriver is the shared Vulkan driver of a Linux app. Wayland and X11
// open one display connection per window, so no display exists before the
// first window: the driver is created when the first surface opens, probed
// against that window, exactly as the device selection needs.
type vulkanDriver struct {
	validation bool

	mu     sync.Mutex
	drv    *vulkan.Driver
	closed bool
}

var _ gpu.Driver = (*vulkanDriver)(nil)

func (d *vulkanDriver) UploadAtlas(atlas *gpu.DeviceAtlas, uploads []gpu.Upload) error {
	d.mu.Lock()
	drv := d.drv
	d.mu.Unlock()
	if drv == nil {
		return errNoWindowSurface
	}
	return drv.UploadAtlas(atlas, uploads)
}

func (d *vulkanDriver) Close() error {
	d.mu.Lock()
	drv := d.drv
	d.drv = nil
	d.closed = true
	d.mu.Unlock()
	if drv == nil {
		return nil
	}
	return drv.Close()
}

func (d *vulkanDriver) driverFor(
	create func(...vulkan.Option) (*vulkan.Driver, error),
) (*vulkan.Driver, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, errors.New("vulkan: driver closed")
	}
	if d.drv != nil {
		return d.drv, nil
	}
	drv, err := create(vulkan.WithValidation(d.validation))
	if err != nil {
		return nil, err
	}
	d.drv = drv
	return drv, nil
}

func (d *vulkanDriver) openSurface(win backend.Window) (gpu.Surface, error) {
	ns, err := present.NativeSurface(win)
	if err != nil {
		return nil, err
	}
	transparent := present.WindowHasAlpha(win)
	switch s := ns.(type) {
	case handle.Wayland:
		drv, err := d.driverFor(func(o ...vulkan.Option) (*vulkan.Driver, error) {
			return vulkan.NewWaylandDriver(s.Display, s.Surface, o...)
		})
		if err != nil {
			return nil, err
		}
		surf, err := drv.NewWaylandSurface(s.Display, s.Surface, transparent)
		if err != nil {
			return nil, err
		}
		return surf, nil
	case handle.Xlib:
		drv, err := d.driverFor(func(o ...vulkan.Option) (*vulkan.Driver, error) {
			return vulkan.NewXlibDriver(s.Display, s.Window, o...)
		})
		if err != nil {
			return nil, err
		}
		surf, err := drv.NewXlibSurface(s.Display, s.Window, transparent)
		if err != nil {
			return nil, err
		}
		return surf, nil
	}
	return nil, fmt.Errorf("gfx: window surface %T is not a supported Linux Vulkan surface", ns)
}

// openGPU returns the Vulkan driver and the function that opens one drawing
// surface per window.
func openGPU(
	opts backend.GPUOptions,
) (gpu.Driver, func(backend.Window) (gpu.Surface, error), error) {
	drv := &vulkanDriver{validation: opts.Validation}
	return drv, drv.openSurface, nil
}
