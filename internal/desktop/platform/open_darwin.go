//go:build darwin

package platform

import "github.com/masterkeysrd/kite/internal/desktop/platform/cocoa"

func openWindow(opts WindowOptions) (Window, error) {
	return cocoa.OpenWindow(opts)
}
