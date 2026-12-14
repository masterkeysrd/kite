package cocoa

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.IMECaretSetter = (*Window)(nil)
	_ backend.AppMenuHoster  = (*Window)(nil)
	_ backend.Anchorer       = (*Window)(nil)
	_ backend.Themer         = (*Window)(nil)
	_ backend.Reporter       = (*Window)(nil)
	_ backend.Dragger        = (*Window)(nil)
	_ backend.Resizer        = (*Window)(nil)
	_ backend.Positioner     = (*Window)(nil)
	_ backend.Floater        = (*Window)(nil)
	_ backend.Fullscreener   = (*Window)(nil)
	_ backend.Maximizer      = (*Window)(nil)
	_ backend.Activator      = (*Window)(nil)
)

// Capabilities reports the window features provided by AppKit.
func (*Window) Capabilities() backend.Caps {
	return backend.CapIME | backend.CapAppMenu | backend.CapContextMenu |
		backend.CapPanel | backend.CapScreenCoords | backend.CapTheme |
		backend.CapBackdrop | backend.CapOpacity | backend.CapTitleBar |
		backend.CapWindowControls | backend.CapOverlayControls | backend.CapWindowSize |
		backend.CapWindowPosition | backend.CapDisplay | backend.CapAlwaysOnTop |
		backend.CapFullscreen | backend.CapWindowState | backend.CapActivation
}
