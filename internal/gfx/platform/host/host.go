package host

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// ErrUnsupportedPlatform is returned when a native windowing backend is not
// implemented for the current operating system.
var ErrUnsupportedPlatform = errors.New(
	"gfx/platform: native windowing not yet implemented on this OS",
)

// OpenWindow opens a native window for opts on the backend selected for the
// running OS and desktop session.
func OpenWindow(opts platform.WindowOptions) (platform.Window, error) {
	return openWindow(opts)
}

// OpenApp opens a shared native application loop capable of hosting multiple
// windows and tray items on the running OS.
func OpenApp(opts platform.AppOptions) (platform.App, error) {
	return openApp(opts)
}
