package wayland

import "github.com/masterkeysrd/kite/internal/gfx/platform"

var (
	_ platform.IMETarget                = (*Window)(nil)
	_ platform.AppMenuTarget            = (*Window)(nil)
	_ platform.CapsChangeTarget         = (*Window)(nil)
	_ platform.WindowMenuTarget         = (*Window)(nil)
	_ platform.PanelTarget              = (*Window)(nil)
	_ platform.FrameSyncTarget          = (*Window)(nil)
	_ platform.ChildPopupTarget         = (*Window)(nil)
	_ platform.ChildPopupWindow         = (*Window)(nil)
	_ platform.ThemeTarget              = (*Window)(nil)
	_ platform.BackdropTarget           = (*Window)(nil)
	_ platform.TransparentSurfaceTarget = (*Window)(nil)
	_ platform.OpacityTarget            = (*Window)(nil)
	_ platform.TitleBarTarget           = (*Window)(nil)
	_ platform.WindowControlsTarget     = (*Window)(nil)
)

var _ platform.CapsReporter = (*Window)(nil)

// Capabilities reports the optional features available on the running
// compositor. The application menu is only advertised when a global menu host
// (KDE AppMenu manager and registrar) is present.
func (w *Window) Capabilities() platform.Caps {
	c := platform.AssertedCaps(w)
	if !w.HasAppMenuHost() {
		c &^= platform.CapAppMenu
	}
	if w.xdgToplevel == 0 {
		c &^= platform.CapFullscreen
	}
	if w.xdgActivation == 0 {
		c &^= platform.CapActivation
	}
	return c
}
