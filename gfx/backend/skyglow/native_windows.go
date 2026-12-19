package skyglow

import (
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/win32"
)

func openApp(opts appOptions) (platform.WindowSystem, error) {
	s := new(win32.System)
	return s, s.Start(opts.StartOptions)
}

func systemDoubleClickInterval() time.Duration {
	return time.Duration(win32.GetDoubleClickTime()) * time.Millisecond
}

func traitsFor(backend.Environment) backend.Traits {
	t := traitsForWindows()
	t.DoubleClickInterval = systemDoubleClickInterval()
	t.ContextMenuTiming = backend.ContextMenuOnRelease

	return t
}

func supportedDrivers() []backend.GPUDriver {
	return []backend.GPUDriver{backend.GPUDriverD3D11}
}
