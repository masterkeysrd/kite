//go:build darwin

package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"
)

var _ platformApp = (*cocoaApp)(nil)

// cocoaApp adapts [cocoa.App] to [platformApp], wrapping each window with a
// swapchain.
type cocoaApp struct {
	*cocoa.App
	r *renderer
}

func (a *cocoaApp) CreateWindow(
	opts backend.WindowOptions,
	handler backend.Handler,
) (backend.Window, error) {
	pw, err := a.App.CreateWindow(opts, handler)
	if err != nil {
		return nil, err
	}
	w := &cocoaWindow{Window: pw, swapchain: a.r.newSwapchain()}
	w.win = w
	return w, nil
}

// cocoaWindow is a Cocoa window that presents. Embedding the concrete window
// keeps every optional target interface it implements.
type cocoaWindow struct {
	*cocoa.Window
	*swapchain
}

var _ backend.Window = (*cocoaWindow)(nil)

// Close frees the swapchain, then closes the window.
func (w *cocoaWindow) Close() {
	w.release()
	w.Window.Close()
}

func openApp(opts appOptions, r *renderer) (platformApp, error) {
	app, err := cocoa.OpenApp(opts.StartOptions)
	if err != nil {
		return nil, err
	}
	return &cocoaApp{App: app, r: r}, nil
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() backend.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) backend.Traits {
	return traitsForDarwin()
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverMetal, backend.GPUDriverVulkan}
}
