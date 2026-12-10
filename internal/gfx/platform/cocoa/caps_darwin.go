package cocoa

import "github.com/masterkeysrd/kite/internal/gfx/platform"

var (
	_ platform.IMETarget                = (*Window)(nil)
	_ platform.AppMenuTarget            = (*Window)(nil)
	_ platform.ContextMenuTarget        = (*Window)(nil)
	_ platform.PanelTarget              = (*Window)(nil)
	_ platform.ScreenCoordsTarget       = (*Window)(nil)
	_ platform.ThemeTarget              = (*Window)(nil)
	_ platform.BackdropTarget           = (*Window)(nil)
	_ platform.TransparentSurfaceTarget = (*Window)(nil)
	_ platform.OpacityTarget            = (*Window)(nil)
	_ platform.TitleBarTarget           = (*Window)(nil)
	_ platform.WindowControlsTarget     = (*Window)(nil)
	_ platform.OverlayControlsTarget    = (*Window)(nil)
)
