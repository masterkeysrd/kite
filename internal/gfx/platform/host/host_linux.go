//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package host

import (
	"errors"
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/wayland"
	"github.com/masterkeysrd/kite/internal/gfx/platform/x11"
)

var (
	_ platformApp = (*waylandApp)(nil)
	_ platformApp = (*x11App)(nil)
)

// waylandApp adapts [wayland.App] to [platformApp], wrapping each window with
// a swapchain.
type waylandApp struct {
	*wayland.App
	r *renderer
}

func (a *waylandApp) CreateWindow(opts backend.WindowOptions) (backend.Window, error) {
	var pw *wayland.Window
	var err error
	if parent, ok := opts.Parent.(*waylandWindow); ok && parent != nil {
		opts.Parent = nil
		pw, err = a.App.CreatePopup(opts, parent.Window)
	} else {
		pw, err = a.App.CreateWindow(opts)
	}
	if err != nil {
		return nil, err
	}
	return wrapWayland(a.r, pw), nil
}

func wrapWayland(r *renderer, pw *wayland.Window) *waylandWindow {
	w := &waylandWindow{Window: pw, swapchain: r.newSwapchain()}
	w.win, w.emit = w, pw.Emit
	return w
}

// waylandWindow is a Wayland window that presents. Embedding the concrete
// window keeps every optional target interface it implements.
type waylandWindow struct {
	*wayland.Window
	*swapchain
}

var (
	_ backend.Window      = (*waylandWindow)(nil)
	_ backend.PopupPlacer = (*waylandWindow)(nil)
)

// Close frees the swapchain, then closes the window.
func (w *waylandWindow) Close() {
	w.release()
	w.Window.Close()
}

// EndFrame submits the frame and tells the surface that the turn presented, so
// its frame callback stays armed.
func (w *waylandWindow) EndFrame() error {
	err := w.swapchain.EndFrame()
	if err == nil {
		w.Window.FramePresented()
	}
	return err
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
	r *renderer
}

func (a *x11App) CreateWindow(opts backend.WindowOptions) (backend.Window, error) {
	pw, err := a.App.CreateWindow(opts)
	if err != nil {
		return nil, err
	}
	w := &x11Window{Window: pw, swapchain: a.r.newSwapchain()}
	w.win, w.emit = w, pw.Emit
	return w, nil
}

// x11Window is an X11 window that presents. Embedding the concrete window
// keeps every optional target interface it implements.
type x11Window struct {
	*x11.Window
	*swapchain
}

var _ backend.Window = (*x11Window)(nil)

// Close frees the swapchain, then closes the window.
func (w *x11Window) Close() {
	w.release()
	w.Window.Close()
}

func openApp(opts appOptions, r *renderer) (platformApp, error) {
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

func selectLinuxApp(
	opts appOptions,
	env linuxEnv,
	openWayland appOpener,
	openX11 appOpener,
) (platformApp, error) {
	switch strings.ToLower(strings.TrimSpace(env.backend)) {
	case "":
		// Auto-detect below.
	case Wayland:
		return openWayland(opts)
	case X11:
		return openX11(opts)
	default:
		return nil, fmt.Errorf("gfx/platform: unknown %s %q (want wayland or x11)", linuxBackendEnvVar, env.backend)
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
			return nil, fmt.Errorf("gfx/platform: wayland failed (%w); x11 fallback failed (%v)", wlErr, x11Err)
		}
		return nil, wlErr
	}

	if env.x11Display != "" {
		return openX11(opts)
	}

	return nil, errors.New("gfx/platform: neither WAYLAND_DISPLAY nor DISPLAY is set")
}

// DefaultTraits returns the platform behavioural conventions for the running
// Linux desktop session.
func DefaultTraits() backend.Traits {
	return traitsFor(CaptureEnvironment())
}

func traitsFor(env Environment) backend.Traits {
	return traitsForLinuxDesktop(env.XDGCurrentDesktop)
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverVulkan}
}
