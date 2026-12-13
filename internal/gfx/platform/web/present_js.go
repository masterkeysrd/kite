package web

import "github.com/masterkeysrd/kite/internal/gfx/platform"

var _ platform.Presenter = (*Window)(nil)

// Present completes the canvas frame on the renderer goroutine.
func (*Window) Present(f platform.Frame, done func(error)) {
	done(f.Present())
}
