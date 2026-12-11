//go:build !(js && wasm)

package web

import (
	"fmt"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// OpenApp reports an unsupported platform error outside js/wasm.
func OpenApp(backend.AppOptions) (backend.App, error) {
	return nil, fmt.Errorf("%w: browser app is only supported on js/wasm", ErrUnsupportedPlatform)
}
