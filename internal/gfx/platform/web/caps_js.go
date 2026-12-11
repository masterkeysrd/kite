package web

import "github.com/masterkeysrd/kite/gfx/backend"

var (
	_ backend.ThemeTarget              = (*Window)(nil)
	_ backend.BackdropTarget           = (*Window)(nil)
	_ backend.TransparentSurfaceTarget = (*Window)(nil)
	_ backend.OpacityTarget            = (*Window)(nil)
)
