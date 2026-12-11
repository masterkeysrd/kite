package cocoa

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.IMECaretSetter    = (*Window)(nil)
	_ backend.AppMenuHoster     = (*Window)(nil)
	_ backend.ContextMenuShower = (*Window)(nil)
	_ backend.Anchorer          = (*Window)(nil)
	_ backend.ScreenMapper      = (*Window)(nil)
	_ backend.Themer            = (*Window)(nil)
	_ backend.Reporter          = (*Window)(nil)
	_ backend.Backdropper       = (*Window)(nil)
	_ backend.Fader             = (*Window)(nil)
	_ backend.TitleBarStyler    = (*Window)(nil)
	_ backend.Dragger           = (*Window)(nil)
	_ backend.Resizer           = (*Window)(nil)
	_ backend.Positioner        = (*Window)(nil)
	_ backend.Floater           = (*Window)(nil)
	_ backend.Fullscreener      = (*Window)(nil)
	_ backend.Maximizer         = (*Window)(nil)
	_ backend.Activator         = (*Window)(nil)
)
