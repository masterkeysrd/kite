package skyglow

import (
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"
)

func openApp(opts appOptions) (platform.WindowSystem, error) {
	s := new(cocoa.System)
	return s, s.Start(opts.StartOptions)
}

func systemDoubleClickInterval() time.Duration {
	return time.Duration(appkit.DoubleClickInterval() * float64(time.Second))
}

func traitsFor(backend.Environment) backend.Traits {
	t := traitsForDarwin()
	t.DoubleClickInterval = systemDoubleClickInterval()
	t.ContextMenuTiming = backend.ContextMenuOnPress

	return t
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverMetal, backend.GPUDriverVulkan}
}
