//go:build linux && !(amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"errors"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// OpenWindow reports an unsupported architecture error on 32-bit Linux.
func OpenWindow(backend.WindowOptions) (backend.Window, error) {
	return nil, errors.New("wayland: unsupported Linux architecture")
}

// OpenApp reports an unsupported architecture error on 32-bit Linux.
func OpenApp(backend.AppOptions) (backend.App, error) {
	return nil, errors.New("wayland: unsupported Linux architecture")
}
