package win32

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.Anchorer            = (*Window)(nil)
	_ backend.Themer              = (*Window)(nil)
	_ backend.Reporter            = (*Window)(nil)
	_ backend.Dragger             = (*Window)(nil)
	_ backend.ControlRegionSetter = (*Window)(nil)
)

// Capabilities reports the compiled-in features except the overlay controls,
// which Win32 caption buttons are not.
func (w *Window) Capabilities() backend.Caps {
	return backend.CapIME | backend.CapWindowMenu | backend.CapPanel |
		backend.CapScreenCoords | backend.CapTheme | backend.CapBackdrop |
		backend.CapOpacity | backend.CapTitleBar | backend.CapWindowControls |
		backend.CapHitTestRegions | backend.CapWindowSize | backend.CapWindowPosition |
		backend.CapDisplay | backend.CapAlwaysOnTop | backend.CapFullscreen |
		backend.CapWindowState | backend.CapActivation |
		backend.CapOutboundDrag | backend.CapAccessibility
}
