package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// SurfaceDriver is a GPU driver that also opens a drawing surface for each
// native window.
type SurfaceDriver interface {
	gpu.Driver
	OpenSurface(win platform.Window) (gpu.Surface, error)
}

// DriverSettings is what [NewDriver] needs from the resolved app
// configuration.
type DriverSettings struct {
	Driver     platform.GPUDriver
	Validation bool
}

// DriverSettingsOf returns the driver settings resolved by h. A nil h yields
// the zero settings.
func DriverSettingsOf(h *Host) DriverSettings {
	if h == nil {
		return DriverSettings{}
	}
	r := h.Resolved()
	return DriverSettings{Driver: r.Driver.Value, Validation: r.GPUValidation.Value}
}

// WindowTransparentSurface reports whether win asked for a transparent
// drawing surface.
func WindowTransparentSurface(win platform.Window) bool {
	if ts, ok := win.(platform.TransparentSurfaceTarget); ok {
		return ts.TransparentSurface()
	}
	return false
}
