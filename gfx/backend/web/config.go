package web

import (
	"errors"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// SupportsTray reports that browsers have no system tray.
func (*Backend) SupportsTray() bool { return false }

// CreateTray creates an in-memory item on the polling thread.
func (*Backend) CreateTray(opts backend.TrayOptions) (tray.Tray, error) {
	t := tray.NewMemoryTray()
	if opts.Icon != nil {
		t.SetIcon(tray.Icon{Image: opts.Icon})
	}
	t.SetTooltip(opts.Tooltip)
	t.SetMenu(opts.Menu)
	return t, nil
}

// ErrUnsupportedPlatform is returned by [New] on a target that is not
// js/wasm: the browser backend only runs in a browser.
var ErrUnsupportedPlatform = errors.New("web: the browser backend needs js/wasm")

// Config configures the browser backend. The zero value draws into the first
// canvas of the page.
type Config struct {
	// Canvas is the id of the canvas element the first window draws into.
	// The empty value uses the first canvas of the page, or creates one when
	// the page has none. Further windows take the first unused
	// <canvas data-kite-window> in document order. If none is free, the
	// backend appends a canvas to the body. Closing a window releases its
	// slot and removes only a backend-created canvas.
	Canvas string
}
