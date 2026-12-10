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

type linuxVulkanSurfaceDriver struct{ *vulkan.Driver }

var _ surfaceDriver = linuxVulkanSurfaceDriver{}

func (d linuxVulkanSurfaceDriver) OpenSurface(win platform.Window) (Surface, error) {
	transparent := windowTransparentSurface(win)
	if wl, ok := win.(waylandSurfaceWindow); ok {
		display, surface := wl.WaylandSurface()
		return d.NewWaylandSurface(display, surface, transparent)
	}
	if x11, ok := win.(x11SurfaceWindow); ok {
		display, window := x11.X11Surface()
		return d.NewXlibSurface(display, window, transparent)
	}
	return nil, fmt.Errorf("gfx: window %T does not expose a supported Linux Vulkan surface", win)
}

func newDriver(firstWin platform.Window, _ bool, rs rendererSettings) (surfaceDriver, error) {
	validation := vulkan.WithValidation(rs.validation)
	if wl, ok := firstWin.(waylandSurfaceWindow); ok {
		display, surface := wl.WaylandSurface()
		drv, err := vulkan.NewWaylandDriver(display, surface, validation)
		if err != nil {
			return nil, err
		}
		return linuxVulkanSurfaceDriver{drv}, nil
	}
	if x11, ok := firstWin.(x11SurfaceWindow); ok {
		display, window := x11.X11Surface()
		drv, err := vulkan.NewXlibDriver(display, window, validation)
		if err != nil {
			return nil, err
		}
		return linuxVulkanSurfaceDriver{drv}, nil
	}
	return nil, fmt.Errorf("gfx: window %T does not expose a supported Linux Vulkan surface", firstWin)
}
