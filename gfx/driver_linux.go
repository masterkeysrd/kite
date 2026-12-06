//go:build linux

package gfx

import (
	"fmt"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

type waylandSurfaceWindow interface {
	WaylandSurface() (display, surface uintptr)
}

type x11SurfaceWindow interface {
	X11Surface() (display, window uintptr)
}

func newWindowDriver(win platform.Window) (Driver, error) {
	if wl, ok := win.(waylandSurfaceWindow); ok {
		display, surface := wl.WaylandSurface()
		return vulkan.NewWaylandDriver(display, surface)
	}
	if x11, ok := win.(x11SurfaceWindow); ok {
		display, window := x11.X11Surface()
		return vulkan.NewXlibDriver(display, window)
	}
	return nil, fmt.Errorf("gfx: window %T does not expose a supported Linux Vulkan surface", win)
}
