package x11

import "github.com/masterkeysrd/kite/internal/gfx/platform"

var (
	_ platform.AppMenuTarget            = (*Window)(nil)
	_ platform.CapsChangeTarget         = (*Window)(nil)
	_ platform.PanelTarget              = (*Window)(nil)
	_ platform.ScreenCoordsTarget       = (*Window)(nil)
	_ platform.ThemeTarget              = (*Window)(nil)
	_ platform.BackdropTarget           = (*Window)(nil)
	_ platform.TransparentSurfaceTarget = (*Window)(nil)
	_ platform.OpacityTarget            = (*Window)(nil)
	_ platform.TitleBarTarget           = (*Window)(nil)
	_ platform.WindowControlsTarget     = (*Window)(nil)
)

var _ platform.CapsReporter = (*Window)(nil)

// Capabilities reports the optional features available in the running X11
// session. The application menu is only advertised when a KDE global menu
// registrar is active.
func (w *Window) Capabilities() platform.Caps {
	c := platform.AssertedCaps(w)
	if !w.HasAppMenuHost() {
		c &^= platform.CapAppMenu
	}
	return c
}
