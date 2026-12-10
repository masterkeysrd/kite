//go:build !darwin && !linux && !windows && !(js && wasm)

package host

import "github.com/masterkeysrd/kite/internal/gfx/platform"

func openWindow(platform.WindowOptions) (platform.Window, error) {
	return nil, ErrUnsupportedPlatform
}

func openApp(platform.AppOptions) (platform.App, error) {
	return nil, ErrUnsupportedPlatform
}
