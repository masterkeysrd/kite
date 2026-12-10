package apphook

import (
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Backends replaces the real native backends of a gfx object. A zero field
// leaves the corresponding real backend in place.
type Backends struct {
	// Platform replaces the native [platform.App] event loop. It is honoured
	// by *gfx.App and by the host returned from gfx.TrayPanel.
	Platform platform.App
	// Driver supplies the shared GPU driver used with Platform. It is honoured
	// by *gfx.App only.
	Driver gpu.Driver
	// SurfaceFactory overrides per-window surface creation. It is honoured by
	// *gfx.App only.
	SurfaceFactory func(platform.Window) (gpu.Surface, error)
	// Tray replaces the system tray backend. It is honoured by
	// *gfx.TrayHandle and by the host returned from gfx.TrayPanel.
	Tray tray.Tray
}

// Bind applies b to target, which must be a *gfx.App, *gfx.TrayHandle or the
// gfx.Host returned by gfx.TrayPanel. It must be called before the target
// runs. Bind panics on an unsupported target type. It is set by the gfx
// package at init time and is nil until gfx is linked in.
var Bind func(target any, b Backends)
