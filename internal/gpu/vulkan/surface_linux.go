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

// NewWaylandDriver creates a Vulkan driver presenting onto a Wayland wl_surface via
// VK_KHR_wayland_surface. Swapchain creation is deferred until the first non-zero Resize call.
func NewWaylandDriver(display, surface uintptr) (*Driver, error) {
	return NewWaylandDriverWithOptions(display, surface, false)
}

// NewWaylandDriverWithOptions creates a Vulkan driver presenting onto a Wayland wl_surface via
// VK_KHR_wayland_surface. When transparent is true, swapchains prefer premultiplied composite alpha.
func NewWaylandDriverWithOptions(display, surface uintptr, transparent bool) (*Driver, error) {
	if display == 0 {
		return nil, errors.New("vulkan: nil Wayland wl_display")
	}
	if surface == 0 {
		return nil, errors.New("vulkan: nil Wayland wl_surface")
	}

	s := Surface{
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

	return NewSurfaceDriver(s, 0, 0, 1)
}

// NewXlibDriver creates a Vulkan driver presenting onto an Xlib Window via
// VK_KHR_xlib_surface. Swapchain creation is deferred until the first non-zero Resize call.
func NewXlibDriver(display, window uintptr) (*Driver, error) {
	return NewXlibDriverWithOptions(display, window, false)
}

// NewXlibDriverWithOptions creates a Vulkan driver presenting onto an Xlib Window via
// VK_KHR_xlib_surface. When transparent is true, swapchains prefer premultiplied composite alpha.
func NewXlibDriverWithOptions(display, window uintptr, transparent bool) (*Driver, error) {
	if display == 0 {
		return nil, errors.New("vulkan: nil X11 Display")
	}
	if window == 0 {
		return nil, errors.New("vulkan: nil X11 Window")
	}

	s := Surface{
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

	return NewSurfaceDriver(s, 0, 0, 1)
}
