package host

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
)

// platformApp is what a platform application (Cocoa, Win32, Wayland, X11,
// web) provides, seen through the host's per-OS adapter: an OS event loop
// hosting trays and windows. Its windows are already wrapped, so they present.
type platformApp interface {
	CreateWindow(opts backend.WindowOptions) (backend.Window, error)
	PollEvents(until time.Time, buf []backend.Event) []backend.Event
	Wake()
}

// App pairs a platform application, which only does windowing, with the GPU
// driver that draws into its windows. It resolves every window's options
// through the [Host] before the platform opens it.
type App struct {
	win      platformApp
	h        *Host
	up       backend.Backend
	r        *renderer
	teardown func()

	once     sync.Once
	closeErr error
}

var _ backend.Backend = (*App)(nil)

// CreateWindow resolves opts against the host and creates the window, hidden.
func (a *App) CreateWindow(opts backend.WindowOptions) (backend.Window, error) {
	prepared, _, err := a.h.PrepareWindow(opts)
	if err != nil {
		return nil, err
	}
	return a.win.CreateWindow(prepared)
}

// PollEvents waits for the platform and returns the pending events of every
// window, in OS order, appended to buf. See [backend.Backend.PollEvents].
func (a *App) PollEvents(until time.Time, buf []backend.Event) []backend.Event {
	return a.win.PollEvents(until, buf)
}

// SetModalDelivery sets fn to receive the pending events immediately while an
// OS modal loop (live resize, menu tracking) keeps PollEvents from returning,
// so the windows keep drawing. fn runs on the thread that calls PollEvents.
// Platforms without modal loops ignore it. It is not part of the
// [backend.Backend] contract.
func (a *App) SetModalDelivery(fn func([]backend.Event)) {
	if s, ok := a.win.(interface{ SetModalDelivery(func([]backend.Event)) }); ok {
		s.SetModalDelivery(fn)
	}
}

// Start opens the platform application loop and the GPU driver. It is called
// once, before windows are created.
func (a *App) Start(opts backend.StartOptions) error {
	if a.h.backend == nil && a.win != nil {
		return errors.New("gfx: app already started")
	}
	return a.h.start(a, opts)
}

// SupportsTray reports whether the system has a tray, as the platform reports
// it. It is false before Start and for a platform that cannot tell.
func (a *App) SupportsTray() bool {
	s, ok := a.win.(interface{ SupportsTray() bool })
	return ok && s.SupportsTray()
}

// AddTray adds an item to the system tray (an in-memory tray in a browser) and
// applies the options that are set.
func (a *App) AddTray(opts backend.TrayOptions) (tray.Tray, error) {
	if a.win == nil {
		return nil, errors.New("gfx: app is not started")
	}
	var t tray.Tray
	switch app := a.win.(type) {
	case interface{ OpenTray() (tray.Tray, error) }:
		var err error
		if t, err = app.OpenTray(); err != nil {
			return nil, err
		}
	case backend.TrayService:
		return app.AddTray(opts)
	default:
		return nil, errors.New("gfx: the backend has no system tray")
	}
	if opts.Icon != nil {
		t.SetIcon(tray.Icon{Image: opts.Icon})
	}
	if opts.Tooltip != "" {
		t.SetTooltip(opts.Tooltip)
	}
	if !opts.Menu.IsEmpty() {
		t.SetMenu(opts.Menu)
	}
	return t, nil
}

var _ backend.TrayService = (*App)(nil)

// UploadTextures applies the uploads to the texture pages shared by all
// windows.
func (a *App) UploadTextures(uploads []backend.TextureUpload) error {
	if a.r != nil {
		return a.r.UploadTextures(uploads)
	}
	return a.up.UploadTextures(uploads)
}

// Wake makes a waiting PollEvents return. It is safe from any goroutine.
func (a *App) Wake() { a.win.Wake() }

// Close releases the platform application, runs the teardown, frees the
// swapchains still open and closes the GPU driver, once. The caller calls it
// when its loop ends, or to release an app whose loop never ran.
func (a *App) Close() error {
	a.once.Do(func() {
		if c, ok := a.win.(interface{ Close() }); ok {
			c.Close()
		}
		if a.teardown != nil {
			a.teardown()
		}
		if a.r != nil {
			a.closeErr = a.r.close()
		}
	})
	return a.closeErr
}

type nativeSurfaceWindow interface {
	NativeSurface() handle.Surface
}

func nativeSurface(win backend.Window) (handle.Surface, error) {
	nw, ok := win.(nativeSurfaceWindow)
	if !ok {
		return nil, fmt.Errorf("gfx: window %T does not expose a native surface", win)
	}
	return nw.NativeSurface(), nil
}
