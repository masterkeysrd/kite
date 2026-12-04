//go:build js && wasm

package platform

import "github.com/masterkeysrd/kite/internal/desktop/platform/web"

func openWindow(opts WindowOptions) (Window, error) {
	return web.OpenWindow(opts)
}
