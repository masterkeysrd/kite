package cocoa

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.IMETarget                = (*Window)(nil)
	_ backend.AppMenuTarget            = (*Window)(nil)
	_ backend.ContextMenuTarget        = (*Window)(nil)
	_ backend.PanelTarget              = (*Window)(nil)
	_ backend.ScreenCoordsTarget       = (*Window)(nil)
	_ backend.ThemeTarget              = (*Window)(nil)
	_ backend.BackdropTarget           = (*Window)(nil)
	_ backend.TransparentSurfaceTarget = (*Window)(nil)
	_ backend.OpacityTarget            = (*Window)(nil)
	_ backend.TitleBarTarget           = (*Window)(nil)
	_ backend.WindowControlsTarget     = (*Window)(nil)
	_ backend.OverlayControlsTarget    = (*Window)(nil)
	_ backend.WindowSizeTarget         = (*Window)(nil)
	_ backend.WindowPositionTarget     = (*Window)(nil)
	_ backend.DisplayTarget            = (*Window)(nil)
	_ backend.AlwaysOnTopTarget        = (*Window)(nil)
	_ backend.FullscreenTarget         = (*Window)(nil)
	_ backend.WindowStateTarget        = (*Window)(nil)
	_ backend.ActivationTarget         = (*Window)(nil)
)
