//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.IMECaretSetter = (*Window)(nil)
	_ backend.AppMenuHoster  = (*Window)(nil)
	_ backend.Anchorer       = (*Window)(nil)
	_ backend.Themer         = (*Window)(nil)
	_ backend.Reporter       = (*Window)(nil)
	_ backend.Dragger        = (*Window)(nil)
)

// Capabilities reports the optional features available on the running
// compositor. The application menu is only advertised when a global menu host
// (KDE AppMenu manager and registrar) is present.
func (w *Window) Capabilities() backend.Caps {
	c := backend.CapIME | backend.CapAppMenu | backend.CapWindowMenu |
		backend.CapPanel | backend.CapChildPopupWindow | backend.CapTheme |
		backend.CapBackdrop | backend.CapOpacity | backend.CapTitleBar |
		backend.CapWindowControls | backend.CapWindowSize | backend.CapFullscreen |
		backend.CapWindowState | backend.CapActivation
	if !w.HasAppMenuHost() {
		c &^= backend.CapAppMenu
	}
	if w.xdgToplevel == 0 {
		c &^= backend.CapFullscreen
	}
	if w.xdgActivation == 0 {
		c &^= backend.CapActivation
	}
	return c
}
