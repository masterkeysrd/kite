//go:build js && wasm

package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/web"
)

var _ platformApp = (*webApp)(nil)

// webApp adapts [web.App] to [platformApp], wrapping each window with a
// swapchain.
type webApp struct {
	*web.App
	r *renderer
}

func (a *webApp) CreateWindow(
	opts backend.WindowOptions,
	handler backend.Handler,
) (backend.Window, error) {
	pw, err := a.App.CreateWindow(opts, handler)
	if err != nil {
		return nil, err
	}
	w := &webWindow{Window: pw, swapchain: a.r.newSwapchain()}
	w.win = w
	return w, nil
}

// webWindow is a canvas window that presents. Embedding the concrete window
// keeps every optional target interface it implements.
type webWindow struct {
	*web.Window
	*swapchain
}

var _ backend.Window = (*webWindow)(nil)

// Close frees the swapchain, then closes the window.
func (w *webWindow) Close() {
	w.release()
	w.Window.Close()
}

func openApp(opts appOptions, r *renderer) (platformApp, error) {
	app, err := web.OpenApp(opts.StartOptions)
	if err != nil {
		return nil, err
	}
	return &webApp{App: app, r: r}, nil
}

// DefaultTraits returns the platform behavioural conventions for the running
// environment.
func DefaultTraits() backend.Traits {
	return traitsFor(Environment{})
}

func traitsFor(Environment) backend.Traits {
	return traitsForJS()
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverWebGL}
}
