//go:build !(js && wasm)

package web

import (
	"fmt"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// OpenApp reports an unsupported platform error outside js/wasm.
func OpenApp(platform.AppOptions) (platform.App, error) {
	return nil, fmt.Errorf("%w: browser app is only supported on js/wasm", ErrUnsupportedPlatform)
}
