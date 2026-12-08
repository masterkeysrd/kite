//go:build !windows

package win32

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

// ErrUnsupportedPlatform is returned when calling Win32 windowing constructors
// on non-Windows hosts.
var ErrUnsupportedPlatform = errors.New("win32: native windowing is only supported on Windows")

// OpenWindow reports an unsupported platform error on non-Windows hosts.
func OpenWindow(contract.WindowOptions) (contract.Window, error) {
	return nil, ErrUnsupportedPlatform
}

// OpenApp reports an unsupported platform error on non-Windows hosts.
func OpenApp(contract.AppOptions) (contract.App, error) {
	return nil, ErrUnsupportedPlatform
}
