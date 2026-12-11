//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.AppMenuTarget            = (*Window)(nil)
	_ backend.CapsChangeTarget         = (*Window)(nil)
	_ backend.PanelTarget              = (*Window)(nil)
	_ backend.ScreenCoordsTarget       = (*Window)(nil)
	_ backend.ThemeTarget              = (*Window)(nil)
	_ backend.BackdropTarget           = (*Window)(nil)
	_ backend.TransparentSurfaceTarget = (*Window)(nil)
	_ backend.OpacityTarget            = (*Window)(nil)
	_ backend.TitleBarTarget           = (*Window)(nil)
	_ backend.WindowControlsTarget     = (*Window)(nil)
)

var _ backend.CapsReporter = (*Window)(nil)

// Capabilities reports the optional features available in the running X11
// session. The application menu is only advertised when a KDE global menu
// registrar is active.
func (w *Window) Capabilities() backend.Caps {
	c := backend.AssertedCaps(w)
	if !w.HasAppMenuHost() {
		c &^= backend.CapAppMenu
	}
	return c
}
