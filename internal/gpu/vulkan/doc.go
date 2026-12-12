// Package vulkan renders ordered 2D GPU scenes with Vulkan.
//
// The package is split into a generated ABI layer and the driver that uses it. vk_abi.go
// and vk_api.go are produced by internal/tools/genvulkan from the installed Vulkan headers,
// so struct layouts, constant values and entry point signatures are never transcribed by
// hand, and vk_abi_test.go checks the Go mirrors against numbers clang measured in C. The
// generated entry point methods call purego.SyscallN directly (no reflect.MakeFunc):
// pointer-free calls reuse api.args for zero-allocation dispatch, while calls with Go
// pointers pass uintptr(unsafe.Pointer(p)) directly to satisfy Go's unsafe.Pointer Rule 4.
//
// Shaders are GLSL 450 sources under shaders/, committed alongside the SPIR-V binaries the
// driver embeds. shaders/shaders_test.go recompiles them when a compiler is installed, which
// keeps source and binary from drifting apart.
//
// # Threads
//
// The driver is single-threaded. The backend's GPU goroutine (internal/gfx/present)
// is the only caller of every Driver and Surface method, so Vulkan's external
// synchronization rules hold without a lock: one goroutine owns the instance,
// device, every queue and every swapchain, and submits and presents in a single
// order. The main thread never calls in.
//
// Surfaces are created on the GPU goroutine from the native handle of the
// window (VK_KHR_xlib_surface, VK_KHR_wayland_surface, VK_EXT_metal_surface).
// The Linux platforms load libX11 and libwayland-client themselves, and the
// Vulkan surface only borrows their display and window pointers, so the
// driver's WSI calls share a connection with the main thread. On X11 that is
// safe because the platform calls XInitThreads before it opens the display, which
// makes Xlib lock the connection. On Wayland the Vulkan WSI works on a proxy
// wrapper with an event queue of its own, the supported way to present from a
// thread other than the one dispatching the default queue; a WAYLAND_DEBUG trace
// of Mesa presenting from the GPU goroutine shows its buffer attach and commit
// requests on a separate "mesa vk display queue", so presenting off the main
// thread works. The surface must have a role and have acked its first configure
// before the first present, because the WSI attaches and commits a buffer: the
// Wayland window tells its swapchain when it can take one, and frames ended
// before are dropped (see internal/gfx/present). On macOS the driver sets contentsScale and
// drawableSize on the CAMetalLayer when it creates the surface and again when
// it resizes it, both on the GPU goroutine. The Wayland finding comes from a
// trace on Ubuntu with Mesa; the X11 and macOS combinations have been reasoned
// about from the code and the specifications, not run.
//
// The driver runs on 64-bit macOS and Linux, the platforms whose dlopen ABI the loader can
// drive without cgo. On any other platform or architecture, and in the browser build, the
// constructors in vulkan_other.go report ErrUnsupported.
package vulkan

//go:generate go run ../../tools/genvulkan abi -dir .

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gpu"
)

// ErrUnsupported is returned by every entry point on a platform or architecture Vulkan cannot
// be loaded on.
var ErrUnsupported = errors.New("vulkan: unsupported platform")

var (
	_ gpu.Driver  = (*Driver)(nil)
	_ gpu.Surface = (*Surface)(nil)
)
