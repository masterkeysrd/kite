//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.IMECaretSetter   = (*Window)(nil)
	_ backend.AppMenuHoster    = (*Window)(nil)
	_ backend.CapsChangeTarget = (*Window)(nil)
	_ backend.WindowMenuShower = (*Window)(nil)
	_ backend.Anchorer         = (*Window)(nil)
	_ backend.FrameSyncTarget  = (*Window)(nil)
	_ backend.Themer           = (*Window)(nil)
	_ backend.Reporter         = (*Window)(nil)
	_ backend.Backdropper      = (*Window)(nil)
	_ backend.Fader            = (*Window)(nil)
	_ backend.TitleBarStyler   = (*Window)(nil)
	_ backend.Dragger          = (*Window)(nil)
)

var _ backend.CapsReporter = (*Window)(nil)

// Capabilities reports the optional features available on the running
// compositor. The application menu is only advertised when a global menu host
// (KDE AppMenu manager and registrar) is present.
func (w *Window) Capabilities() backend.Caps {
	c := backend.AssertedCaps(w)
	c &^= backend.CapDisplay | backend.CapOverlayControls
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
