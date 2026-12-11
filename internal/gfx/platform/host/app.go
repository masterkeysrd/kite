package host

import (
	"errors"
	"fmt"
	"sync"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
)

// platformApp is what a platform application (Cocoa, Win32, Wayland, X11,
// web) provides, seen through the host's per-OS adapter: an OS event loop
// hosting trays and windows. Its windows are already wrapped, so they present.
type platformApp interface {
	OpenWindow(opts backend.WindowOptions, handler backend.Handler) (backend.Window, error)
	OpenTray() (tray.Tray, error)
	Wake()
	Run() error
	Quit()
}

// App pairs a platform application, which only does windowing, with the GPU
// driver that draws into its windows. It resolves every window's options
// through the [Host] before the platform opens it.
type App struct {
	win      platformApp
	h        *Host
	up       backend.App
	r        *renderer
	teardown func()

	once     sync.Once
	closeErr error
}

var _ backend.App = (*App)(nil)

// OpenWindow resolves opts against the host and opens the window.
func (a *App) OpenWindow(
	opts backend.WindowOptions,
	handler backend.Handler,
) (backend.Window, error) {
	prepared, _, err := a.h.PrepareWindow(opts)
	if err != nil {
		return nil, err
	}
	return a.win.OpenWindow(prepared, handler)
}

// OpenTray opens a system tray item.
func (a *App) OpenTray() (tray.Tray, error) { return a.win.OpenTray() }

// UploadTextures applies the uploads to the texture pages shared by all
// windows.
func (a *App) UploadTextures(uploads []backend.TextureUpload) error {
	if a.r != nil {
		return a.r.UploadTextures(uploads)
	}
	return a.up.UploadTextures(uploads)
}

// Wake interrupts the event loop so queued work runs.
func (a *App) Wake() { a.win.Wake() }

// Quit asks the event loop to exit.
func (a *App) Quit() { a.win.Quit() }

// Run drives the event loop until Quit, then runs the teardown and closes the
// GPU driver.
func (a *App) Run() error {
	return errors.Join(a.win.Run(), a.Close())
}

// Close runs the teardown, frees the swapchains still open and closes the GPU
// driver, once. Run calls it when the loop ends; callers call it to release an
// app whose loop never ran.
func (a *App) Close() error {
	a.once.Do(func() {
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
