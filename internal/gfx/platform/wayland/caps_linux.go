package wayland

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.IMETarget                = (*Window)(nil)
	_ backend.AppMenuTarget            = (*Window)(nil)
	_ backend.CapsChangeTarget         = (*Window)(nil)
	_ backend.WindowMenuTarget         = (*Window)(nil)
	_ backend.PanelTarget              = (*Window)(nil)
	_ backend.FrameSyncTarget          = (*Window)(nil)
	_ backend.ChildPopupTarget         = (*Window)(nil)
	_ backend.ChildPopupWindow         = (*Window)(nil)
	_ backend.ThemeTarget              = (*Window)(nil)
	_ backend.BackdropTarget           = (*Window)(nil)
	_ backend.TransparentSurfaceTarget = (*Window)(nil)
	_ backend.OpacityTarget            = (*Window)(nil)
	_ backend.TitleBarTarget           = (*Window)(nil)
	_ backend.WindowControlsTarget     = (*Window)(nil)
)

var _ backend.CapsReporter = (*Window)(nil)

// Capabilities reports the optional features available on the running
// compositor. The application menu is only advertised when a global menu host
// (KDE AppMenu manager and registrar) is present.
func (w *Window) Capabilities() backend.Caps {
	c := backend.AssertedCaps(w)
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
