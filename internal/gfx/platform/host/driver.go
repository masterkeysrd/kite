package host

import "github.com/masterkeysrd/kite/gfx/backend"

// alphaSurface is implemented by platform windows whose drawing surface needs
// an alpha channel even without a see-through backdrop, such as rounded
// panels whose corners show the desktop.
type alphaSurface interface {
	NeedsAlphaSurface() bool
}

// WindowHasAlpha reports whether win's drawing surface needs an alpha channel:
// something shows through the window (its backdrop is not opaque), or the
// platform needs alpha for the window's shape.
func WindowHasAlpha(win backend.Window) bool {
	if bt, ok := win.(backend.Backdropper); ok && bt.BackdropActive() {
		return true
	}
	if as, ok := win.(alphaSurface); ok {
		return as.NeedsAlphaSurface()
	}
	return false
}
