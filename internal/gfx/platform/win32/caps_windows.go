package win32

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.IMETarget                = (*Window)(nil)
	_ backend.WindowMenuTarget         = (*Window)(nil)
	_ backend.PanelTarget              = (*Window)(nil)
	_ backend.ScreenCoordsTarget       = (*Window)(nil)
	_ backend.ThemeTarget              = (*Window)(nil)
	_ backend.BackdropTarget           = (*Window)(nil)
	_ backend.TransparentSurfaceTarget = (*Window)(nil)
	_ backend.OpacityTarget            = (*Window)(nil)
	_ backend.TitleBarTarget           = (*Window)(nil)
	_ backend.WindowControlsTarget     = (*Window)(nil)
	_ backend.ControlRegionsTarget     = (*Window)(nil)
)
