package win32

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.IMECaretSetter      = (*Window)(nil)
	_ backend.WindowMenuShower    = (*Window)(nil)
	_ backend.Anchorer            = (*Window)(nil)
	_ backend.ScreenMapper        = (*Window)(nil)
	_ backend.Themer              = (*Window)(nil)
	_ backend.Reporter            = (*Window)(nil)
	_ backend.Backdropper         = (*Window)(nil)
	_ backend.Fader               = (*Window)(nil)
	_ backend.TitleBarStyler      = (*Window)(nil)
	_ backend.Dragger             = (*Window)(nil)
	_ backend.ControlRegionSetter = (*Window)(nil)
	_ backend.CapsReporter        = (*Window)(nil)
)

// Capabilities reports the compiled-in features except the overlay controls,
// which Win32 caption buttons are not.
func (w *Window) Capabilities() backend.Caps {
	return backend.AssertedCaps(w) &^ backend.CapOverlayControls
}
