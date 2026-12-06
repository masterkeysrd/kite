//go:build !windows

package win32

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

// OpenWindow reports an unsupported platform error on non-Windows hosts.
func OpenWindow(contract.WindowOptions) (contract.Window, error) {
	return nil, errors.New("win32: native windowing is only supported on Windows")
}
