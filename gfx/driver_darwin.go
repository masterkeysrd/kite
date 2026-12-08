package gfx

import (
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

const driverEnvVar = "KITE_GFX_DRIVER"

func newWindowDriver(win platform.Window) (Driver, error) {
	surface := win.SurfaceHandle()
	transparent := false
	if ts, ok := win.(contract.TransparentSurfaceTarget); ok {
		transparent = ts.TransparentSurface()
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv(driverEnvVar))) {
	case "", "metal":
		return metal.NewLayerDriverWithOptions(surface, transparent)
	case "vulkan":
		return vulkan.NewMetalLayerDriverWithOptions(surface, transparent)
	default:
		return nil, fmt.Errorf("gfx: unknown %s %q (want metal or vulkan)", driverEnvVar, os.Getenv(driverEnvVar))
	}
}
