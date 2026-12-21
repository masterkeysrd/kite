//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.AppMenuHoster = (*Window)(nil)
	_ backend.Anchorer      = (*Window)(nil)
	_ backend.Themer        = (*Window)(nil)
	_ backend.Reporter      = (*Window)(nil)
	_ backend.Dragger       = (*Window)(nil)
)

// Capabilities reports the optional features available in the running X11
// session. The application menu is only advertised when a KDE global menu
// registrar is active.
func (w *Window) Capabilities() backend.Caps {
	c := backend.CapAppMenu | backend.CapPanel | backend.CapScreenCoords |
		backend.CapTheme | backend.CapBackdrop | backend.CapOpacity | backend.CapTitleBar |
		backend.CapWindowControls | backend.CapWindowSize | backend.CapWindowPosition |
		backend.CapDisplay | backend.CapAlwaysOnTop | backend.CapFullscreen |
		backend.CapWindowState | backend.CapActivation | backend.CapOutboundDrag |
		backend.CapAccessibility
	if !w.HasAppMenuHost() {
		c &^= backend.CapAppMenu
	}
	if w.ime.available.Load() {
		c |= backend.CapIME
	}
	return c
}
