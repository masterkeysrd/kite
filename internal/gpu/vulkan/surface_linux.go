//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	waylandSurfaceExtensionName = "VK_KHR_wayland_surface"
	xlibSurfaceExtensionName    = "VK_KHR_xlib_surface"
)

// waylandSurfaceCreateInfoKHR mirrors VkWaylandSurfaceCreateInfoKHR from vulkan_wayland.h.
type waylandSurfaceCreateInfoKHR struct {
	SType   uint32
	PNext   uintptr
	Flags   uint32
	Display uintptr
	Surface uintptr
}

// xlibSurfaceCreateInfoKHR mirrors VkXlibSurfaceCreateInfoKHR from vulkan_xlib.h.
type xlibSurfaceCreateInfoKHR struct {
	SType  uint32
	PNext  uintptr
	Flags  uint32
	Dpy    uintptr
	Window uintptr
}

func waylandSurfaceDesc(display, surface uintptr, transparent bool) SurfaceDesc {
	return SurfaceDesc{
		InstanceExtension: waylandSurfaceExtensionName,
		Transparent:       transparent,
		Create: func(instance uintptr, resolve func(name string) uintptr) (uintptr, error) {
			proc := resolve("vkCreateWaylandSurfaceKHR")
			if proc == 0 {
				return 0, errors.New("vulkan: entry point vkCreateWaylandSurfaceKHR unavailable")
			}
			info := waylandSurfaceCreateInfoKHR{
				SType:   structureTypeWaylandSurfaceCreateInfoKhr,
				Display: display,
				Surface: surface,
			}
			var handle uintptr
			r, _, _ := purego.SyscallN(
				proc,
				instance,
				uintptr(unsafe.Pointer(&info)),
				0,
				uintptr(unsafe.Pointer(&handle)),
			)
			runtime.KeepAlive(info)
			if err := resultError("vkCreateWaylandSurfaceKHR", vkResult(int32(r))); err != nil {
				return 0, err
			}
			return handle, nil
		},
	}
}

func xlibSurfaceDesc(display, window uintptr, transparent bool) SurfaceDesc {
	return SurfaceDesc{
		InstanceExtension: xlibSurfaceExtensionName,
		Transparent:       transparent,
		Create: func(instance uintptr, resolve func(name string) uintptr) (uintptr, error) {
			proc := resolve("vkCreateXlibSurfaceKHR")
			if proc == 0 {
				return 0, errors.New("vulkan: entry point vkCreateXlibSurfaceKHR unavailable")
			}
			info := xlibSurfaceCreateInfoKHR{
				SType:  structureTypeXlibSurfaceCreateInfoKhr,
				Dpy:    display,
				Window: window,
			}
			var handle uintptr
			r, _, _ := purego.SyscallN(
				proc,
				instance,
				uintptr(unsafe.Pointer(&info)),
				0,
				uintptr(unsafe.Pointer(&handle)),
			)
			runtime.KeepAlive(info)
			if err := resultError("vkCreateXlibSurfaceKHR", vkResult(int32(r))); err != nil {
				return 0, err
			}
			return handle, nil
		},
	}
}

// NewWaylandDriver creates a presentation-capable Vulkan Driver probed against a Wayland
// wl_surface via VK_KHR_wayland_surface.
func NewWaylandDriver(display, surface uintptr, opts ...Option) (*Driver, error) {
	if display == 0 {
		return nil, errors.New("vulkan: nil Wayland wl_display")
	}
	if surface == 0 {
		return nil, errors.New("vulkan: nil Wayland wl_surface")
	}
	return NewSurfaceDriver(waylandSurfaceDesc(display, surface, false), opts...)
}

// NewWaylandSurface creates a presentation Surface for a Wayland wl_surface via
// VK_KHR_wayland_surface. Swapchain creation is deferred until the first non-zero Resize call.
func (d *Driver) NewWaylandSurface(display, surface uintptr, transparent bool) (*Surface, error) {
	if display == 0 {
		return nil, errors.New("vulkan: nil Wayland wl_display")
	}
	if surface == 0 {
		return nil, errors.New("vulkan: nil Wayland wl_surface")
	}
	return d.NewSurface(waylandSurfaceDesc(display, surface, transparent), 0, 0, 1)
}

// NewXlibDriver creates a presentation-capable Vulkan Driver probed against an Xlib Window
// via VK_KHR_xlib_surface.
func NewXlibDriver(display, window uintptr, opts ...Option) (*Driver, error) {
	if display == 0 {
		return nil, errors.New("vulkan: nil X11 Display")
	}
	if window == 0 {
		return nil, errors.New("vulkan: nil X11 Window")
	}
	return NewSurfaceDriver(xlibSurfaceDesc(display, window, false), opts...)
}

// NewXlibSurface creates a presentation Surface for an Xlib Window via VK_KHR_xlib_surface.
// Swapchain creation is deferred until the first non-zero Resize call.
func (d *Driver) NewXlibSurface(display, window uintptr, transparent bool) (*Surface, error) {
	if display == 0 {
		return nil, errors.New("vulkan: nil X11 Display")
	}
	if window == 0 {
		return nil, errors.New("vulkan: nil X11 Window")
	}
	return d.NewSurface(xlibSurfaceDesc(display, window, transparent), 0, 0, 1)
}
