// Package metal renders ordered 2D GPU scenes using macOS Metal.
//
// # Threads
//
// The renderer acquires the drawable, encodes and commits the commands,
// waits for scheduling and retains the drawable across its autorelease pool.
// Cocoa calls Present on the main thread inside a Core Animation transaction.
// Present releases the drawable. The renderer sets drawableSize in Resize.
//
// CAMetalLayer opaque has one writer: the driver sets it in
// [Surface.SetTransparent] on the GPU goroutine, from whether the window needs
// an alpha channel (a backdrop is active, or the platform needs alpha for the
// window's shape). The Cocoa platform sets the NSWindow's own opacity and
// background with the backdrop on the main thread, and never the layer's.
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
