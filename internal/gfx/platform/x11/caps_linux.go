//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.AppMenuHoster    = (*Window)(nil)
	_ backend.CapsChangeTarget = (*Window)(nil)
	_ backend.Anchorer         = (*Window)(nil)
	_ backend.ScreenMapper     = (*Window)(nil)
	_ backend.Themer           = (*Window)(nil)
	_ backend.Reporter         = (*Window)(nil)
	_ backend.Backdropper      = (*Window)(nil)
	_ backend.Fader            = (*Window)(nil)
	_ backend.TitleBarStyler   = (*Window)(nil)
	_ backend.Dragger          = (*Window)(nil)
)

var _ backend.CapsReporter = (*Window)(nil)

// Capabilities reports the optional features available in the running X11
// session. The application menu is only advertised when a KDE global menu
// registrar is active.
func (w *Window) Capabilities() backend.Caps {
	c := backend.AssertedCaps(w)
	c &^= backend.CapOverlayControls
	if !w.HasAppMenuHost() {
		c &^= backend.CapAppMenu
	}
	return c
}
