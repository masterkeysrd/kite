//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import "github.com/masterkeysrd/kite/internal/gfx/platform"

var _ platform.Presenter = (*Window)(nil)

// Present reports a successful buffer commit before releasing the frame.
func (w *Window) Present(f platform.Frame, done func(error)) {
	w.displayClock.arm(w)
	err := f.Present()
	if err == nil {
		w.FramePresented()
	} else {
		w.displayClock.cancel()
	}
	done(err)
}
