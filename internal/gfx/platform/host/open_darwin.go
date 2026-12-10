//go:build darwin

package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"
)

func openWindow(opts platform.WindowOptions) (platform.Window, error) {
	return cocoa.OpenWindow(opts)
}

func openApp(opts platform.AppOptions) (platform.App, error) {
	return cocoa.OpenApp(opts)
}
