package gfx

import (
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan"
)

const driverEnvVar = "KITE_GFX_DRIVER"

func newWindowDriver(surface uintptr) (Driver, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(driverEnvVar))) {
	case "", "metal":
		return metal.NewLayerDriver(surface)
	case "vulkan":
		return vulkan.NewMetalLayerDriver(surface)
	default:
		return nil, fmt.Errorf("gfx: unknown %s %q (want metal or vulkan)", driverEnvVar, os.Getenv(driverEnvVar))
	}
}
