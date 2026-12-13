//go:build darwin

package skyglow

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"
	"github.com/masterkeysrd/kite/internal/gfx/present"
)

var _ platformApp = (*cocoaApp)(nil)

// cocoaApp adapts [cocoa.App] to [platformApp], wrapping each window with a
// swapchain.
type cocoaApp struct {
	*cocoa.App
	r *present.Renderer
}

func (a *cocoaApp) CreateWindow(opts backend.WindowOptions, in backend.Inbox) (backend.Window, error) {
	sc := a.r.NewSwapchain()
	pw, err := a.App.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	w := &cocoaWindow{Window: pw, Swapchain: sc}
	w.Attach(w, pw.Emit)
	pw.BindResize(sc)
	return w, nil
}

// cocoaWindow is a Cocoa window that presents. Embedding the concrete window
// keeps every optional target interface it implements.
type cocoaWindow struct {
	*cocoa.Window
	*present.Swapchain
}

var _ backend.Window = (*cocoaWindow)(nil)

func (w *cocoaWindow) Show() {
	w.NativeChange(present.Show, w.Window)
}

func (w *cocoaWindow) Hide() {
	w.NativeChange(present.Hide, w.Window)
}

func (w *cocoaWindow) Close() {
	w.NativeChange(present.Close, w.Window)
}

func (w *cocoaWindow) ShowAtScreen(p geom.Point) {
	w.AtScreen(w.Window, p)
}

func (w *cocoaWindow) ShowAnchored(r geom.Rect, anchored bool) {
	mode := present.Unanchored
	if anchored {
		mode = present.Anchored
	}
	w.AtAnchor(w.Window, r, mode)
}

func openApp(opts appOptions, r *present.Renderer) (platformApp, error) {
	app, err := cocoa.OpenApp(opts.StartOptions)
	if err != nil {
		return nil, err
	}
	return &cocoaApp{App: app, r: r}, nil
}

func traitsFor(backend.Environment) backend.Traits {
	return traitsForDarwin()
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverMetal, backend.GPUDriverVulkan}
}
