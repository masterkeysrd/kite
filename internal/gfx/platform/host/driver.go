package host

import "github.com/masterkeysrd/kite/gfx/backend"

// WindowTransparentSurface reports whether win asked for a transparent
// drawing surface.
func WindowTransparentSurface(win backend.Window) bool {
	if ts, ok := win.(backend.TransparentSurfaceTarget); ok {
		return ts.TransparentSurface()
	}
	return false
}
