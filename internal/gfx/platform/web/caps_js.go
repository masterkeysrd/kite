package web

import "github.com/masterkeysrd/kite/internal/gfx/platform"

var (
	_ platform.ThemeTarget              = (*Window)(nil)
	_ platform.BackdropTarget           = (*Window)(nil)
	_ platform.TransparentSurfaceTarget = (*Window)(nil)
	_ platform.OpacityTarget            = (*Window)(nil)
)
