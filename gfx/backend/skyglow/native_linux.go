//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package skyglow

import (
	"errors"
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/wayland"
	"github.com/masterkeysrd/kite/internal/gfx/platform/x11"
	"github.com/masterkeysrd/kite/internal/gfx/present"
)

var (
	_ platformApp = (*waylandApp)(nil)
	_ platformApp = (*x11App)(nil)
)

// waylandApp adapts [wayland.App] to [platformApp], wrapping each window with
// a swapchain.
type waylandApp struct {
	*wayland.App
	r *present.Renderer
}

func (a *waylandApp) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	var pw *wayland.Window
	var err error
	if parent, ok := opts.Parent.(*waylandWindow); ok && parent != nil {
		opts.Parent = nil
		pw, err = a.CreatePopup(opts, parent.Window, in)
	} else {
		pw, err = a.App.CreateWindow(opts, in)
	}
	if err != nil {
		return nil, err
	}
	return wrapWayland(a.r, pw), nil
}

func wrapWayland(r *present.Renderer, pw *wayland.Window) *waylandWindow {
	w := &waylandWindow{Window: pw, Swapchain: r.NewSwapchain()}
	w.Attach(w, pw.Emit)
	w.OnPresented(pw.FramePresented)
	pw.OnReadyChange(func(ready bool) {
		if ready {
			w.Configured()
		} else {
			w.RequireConfigure()
		}
	})
	return w
}

// waylandWindow is a Wayland window that presents. Embedding the concrete
// window keeps every optional target interface it implements.
type waylandWindow struct {
	*wayland.Window
	*present.Swapchain
}

var (
	_ backend.Window      = (*waylandWindow)(nil)
	_ backend.PopupPlacer = (*waylandWindow)(nil)
)

func (w *waylandWindow) Show() {
	w.NativeChange(present.Show, w.Window)
}

func (w *waylandWindow) Hide() {
	w.NativeChange(present.Hide, w.Window)
}

func (w *waylandWindow) Close() {
	w.NativeChange(present.Close, w.Window)
}

func (w *waylandWindow) ShowAnchored(r geom.Rect, anchored bool) {
	mode := present.Unanchored
	if anchored {
		mode = present.Anchored
	}
	w.AtAnchor(w.Window, r, mode)
}
func (w *waylandWindow) ShowRelativeToParent(r geom.Rect, width, height float32, grab bool) bool {
	w.Place(w.Window, present.Placement{
		Rect:   r,
		Width:  width,
		Height: height,
		Grab:   grab,
	})
	return true
}

// Capabilities adds the popup placement the platform window does not
// advertise itself.
func (w *waylandWindow) Capabilities() backend.Caps {
	return w.Window.Capabilities() | backend.CapChildPopupWindow
}

// x11App adapts [x11.App] to [platformApp], wrapping each window with a
// swapchain.
type x11App struct {
	*x11.App
	r *present.Renderer
}

func (a *x11App) CreateWindow(opts backend.WindowOptions, in backend.Inbox) (backend.Window, error) {
	sc := a.r.NewSwapchain()
	pw, err := a.App.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	w := &x11Window{Window: pw, Swapchain: sc}
	w.Attach(w, pw.Emit)
	return w, nil
}

// x11Window is an X11 window that presents. Embedding the concrete window
// keeps every optional target interface it implements.
type x11Window struct {
	*x11.Window
	*present.Swapchain
}

var _ backend.Window = (*x11Window)(nil)

func (w *x11Window) Show() {
	w.NativeChange(present.Show, w.Window)
}

func (w *x11Window) Hide() {
	w.NativeChange(present.Hide, w.Window)
}

func (w *x11Window) Close() {
	w.NativeChange(present.Close, w.Window)
}

func (w *x11Window) ShowAtScreen(p geom.Point) {
	w.AtScreen(w.Window, p)
}

func (w *x11Window) ShowAnchored(r geom.Rect, anchored bool) {
	mode := present.Unanchored
	if anchored {
		mode = present.Anchored
	}
	w.AtAnchor(w.Window, r, mode)
}

func openApp(opts appOptions, r *present.Renderer) (platformApp, error) {
	return selectLinuxApp(
		opts,
		linuxEnv{
			backend:        backendName(opts.DisplayBackend),
			waylandDisplay: opts.Env.WaylandDisplay,
			x11Display:     opts.Env.Display,
		},
		func(o appOptions) (platformApp, error) {
			app, err := wayland.OpenApp(o.StartOptions, o.Env)
			if err != nil {
				return nil, err
			}
			return &waylandApp{App: app, r: r}, nil
		},
		func(o appOptions) (platformApp, error) {
			app, err := x11.OpenApp(o.StartOptions, o.Env)
			if err != nil {
				return nil, err
			}
			return &x11App{App: app, r: r}, nil
		},
	)
}

type appOpener func(appOptions) (platformApp, error)

func backendName(b backend.LinuxDisplayBackend) string {
	switch b {
	case backend.LinuxBackendWayland:
		return displayWayland
	case backend.LinuxBackendX11:
		return displayX11
	default:
		return ""
	}
}

func selectLinuxApp(
	opts appOptions,
	env linuxEnv,
	openWayland appOpener,
	openX11 appOpener,
) (platformApp, error) {
	switch strings.ToLower(strings.TrimSpace(env.backend)) {
	case "":
	case displayWayland:
		return openWayland(opts)
	case displayX11:
		return openX11(opts)
	default:
		return nil, fmt.Errorf(
			"skyglow: unknown %s %q (want wayland or x11)", linuxBackendEnvVar, env.backend,
		)
	}

	if env.waylandDisplay != "" {
		app, wlErr := openWayland(opts)
		if wlErr == nil {
			return app, nil
		}
		if env.x11Display != "" {
			app, x11Err := openX11(opts)
			if x11Err == nil {
				return app, nil
			}
			return nil, fmt.Errorf(
				"skyglow: wayland failed (%w); x11 fallback failed (%v)", wlErr, x11Err,
			)
		}
		return nil, wlErr
	}

	if env.x11Display != "" {
		return openX11(opts)
	}

	return nil, errors.New("skyglow: neither WAYLAND_DISPLAY nor DISPLAY is set")
}

func traitsFor(env backend.Environment) backend.Traits {
	return traitsForLinuxDesktop(env.XDGCurrentDesktop)
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverVulkan}
}
