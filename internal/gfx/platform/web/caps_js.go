package web

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.Themer       = (*Window)(nil)
	_ backend.Reporter     = (*Window)(nil)
	_ backend.Backdropper  = (*Window)(nil)
	_ backend.Fader        = (*Window)(nil)
	_ backend.CapsReporter = (*Window)(nil)
)

// Capabilities reports the compiled-in features except the facts a page cannot
// know: its monitor and native controls to overlay.
func (w *Window) Capabilities() backend.Caps {
	return backend.AssertedCaps(w) &^ (backend.CapDisplay | backend.CapOverlayControls)
}
