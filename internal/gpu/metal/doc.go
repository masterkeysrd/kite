// Package metal renders ordered 2D GPU scenes using macOS Metal.
//
// # Threads
//
// The driver is single-threaded: the GPU goroutine of the backend's renderer
// (internal/gfx/present) is the only caller of every Driver and Surface method,
// so nothing here takes a lock. The main thread never calls into it.
//
// Off the main thread the driver uses only what Core Animation and Metal
// allow there: it obtains drawables with CAMetalLayer nextDrawable, encodes
// and commits command buffers, and presents with presentDrawable. It sets the
// layer's drawableSize in [Surface.Resize] only, on the GPU goroutine, from the
// pixel size of the frame being drawn. The Cocoa platform no longer touches
// drawableSize when a view resizes; it only reports the new size to the
// window's inbox.
//
// CAMetalLayer opaque has one writer: the driver sets it in
// [Surface.SetTransparent] on the GPU goroutine, from whether the window needs
// an alpha channel (a backdrop is active, or the platform needs alpha for the
// window's shape). The Cocoa platform sets the NSWindow's own opacity and
// background with the backdrop on the main thread, and never the layer's. This
// has been reasoned about, not run: the sandbox the change was made in has no
// window server or GPU.
package metal

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gpu"
)

var (
	ErrUnsupported               = errors.New("metal: unsupported platform")
	ErrNoMetalDevice             = errors.New("metal: no Metal device available")
	_                gpu.Driver  = (*Driver)(nil)
	_                gpu.Surface = (*Surface)(nil)
)
