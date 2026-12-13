package win32

import "github.com/masterkeysrd/kite/internal/gfx/platform"

var _ platform.Presenter = (*Window)(nil)

// Present hands the frame to Windows on the renderer goroutine.
func (w *Window) Present(f platform.Frame, done func(error)) {
	err := f.Present()
	w.ticks.present(f)
	done(err)
}
