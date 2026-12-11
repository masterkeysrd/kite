//go:build windows

package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/win32"
)

var _ platformApp = (*win32App)(nil)

// win32App adapts [win32.App] to [platformApp], wrapping each window with a
// swapchain.
type win32App struct {
	*win32.App
	r *renderer
}

func (a *win32App) CreateWindow(
	opts backend.WindowOptions,
	handler backend.Handler,
) (backend.Window, error) {
	pw, err := a.App.CreateWindow(opts, handler)
	if err != nil {
		return nil, err
	}
	w := &win32Window{Window: pw, swapchain: a.r.newSwapchain()}
	w.win = w
	return w, nil
}

// win32Window is a Win32 window that presents. Embedding the concrete window
// keeps every optional target interface it implements.
type win32Window struct {
	*win32.Window
	*swapchain
}

var _ backend.Window = (*win32Window)(nil)

// Close frees the swapchain, then closes the window.
func (w *win32Window) Close() {
	w.release()
	w.Window.Close()
}

func openApp(opts appOptions, r *renderer) (platformApp, error) {
	app, err := win32.OpenApp(opts.StartOptions)
	if err != nil {
		return nil, err
	}
	return &win32App{App: app, r: r}, nil
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() backend.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) backend.Traits {
	return traitsForWindows()
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverD3D11}
}
