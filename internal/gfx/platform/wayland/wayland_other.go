//go:build linux && !(amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

// OpenWindow reports an unsupported architecture error on 32-bit Linux.
func OpenWindow(contract.WindowOptions) (contract.Window, error) {
	return nil, errors.New("wayland: unsupported Linux architecture")
}

// OpenApp reports an unsupported architecture error on 32-bit Linux.
func OpenApp(contract.AppOptions) (contract.App, error) {
	return nil, errors.New("wayland: unsupported Linux architecture")
}
