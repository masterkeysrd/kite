//go:build darwin

package platform

import "github.com/masterkeysrd/kite/internal/gfx/platform/cocoa"

func openWindow(opts WindowOptions) (Window, error) {
	return cocoa.OpenWindow(opts)
}

func openApp(opts AppOptions) (App, error) {
	return cocoa.OpenApp(opts)
}
