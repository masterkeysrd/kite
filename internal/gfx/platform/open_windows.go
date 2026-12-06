//go:build windows

package platform

import "github.com/masterkeysrd/kite/internal/gfx/platform/win32"

func openWindow(opts WindowOptions) (Window, error) {
	return win32.OpenWindow(opts)
}
