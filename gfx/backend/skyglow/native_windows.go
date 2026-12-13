//go:build windows

package skyglow

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/win32"
	"github.com/masterkeysrd/kite/internal/gfx/present"
)

var _ platformApp = (*win32App)(nil)

// win32App adapts [win32.App] to [platformApp], wrapping each window with a
// swapchain.
type win32App struct {
	*win32.App
	r *present.Renderer
}

func (a *win32App) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	sc := a.r.NewSwapchain()
	pw, err := a.App.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	w := &win32Window{Window: pw, Swapchain: sc}
	w.Attach(w, pw.Emit)
	pw.BindResize(sc)
	return w, nil
}

// win32Window is a Win32 window that presents. Embedding the concrete window
// keeps every optional target interface it implements.
type win32Window struct {
	*win32.Window
	*present.Swapchain
}

var _ backend.Window = (*win32Window)(nil)

func (w *win32Window) Show()                     { w.NativeChange(present.Show, w.Window) }
func (w *win32Window) Hide()                     { w.NativeChange(present.Hide, w.Window) }
func (w *win32Window) Close()                    { w.NativeChange(present.Close, w.Window) }
func (w *win32Window) ShowAtScreen(p geom.Point) { w.AtScreen(w.Window, p) }
func (w *win32Window) ShowAnchored(r geom.Rect, anchored bool) {
	mode := present.Unanchored
	if anchored {
		mode = present.Anchored
	}
	w.AtAnchor(w.Window, r, mode)
}

func openApp(opts appOptions, r *present.Renderer) (platformApp, error) {
	app, err := win32.OpenApp(opts.StartOptions)
	if err != nil {
		return nil, err
	}
	return &win32App{App: app, r: r}, nil
}

func traitsFor(backend.Environment) backend.Traits {
	return traitsForWindows()
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverD3D11}
}
