//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import "github.com/masterkeysrd/kite/internal/gfx/platform"

var _ platform.Presenter = (*Window)(nil)

// Present hands the frame to X11 on the renderer goroutine.
func (*Window) Present(f platform.Frame, done func(error)) {
	done(f.Present())
}
