// Package platform defines windowing, presentation and display pacing contracts.
// Start, CreateWindow and PollEvents run synchronously on the app thread.
// Native window commands use a private FIFO per system. Only published facts
// and immutable handles can be read directly. Present bypasses that FIFO.
// Tick sources receive demand under the surface lock and dispatch native
// work asynchronously. Only Windows and X11 use a refresh timer fallback.
package platform

import "github.com/masterkeysrd/kite/internal/gfx/handle"

// PresentWake receives a coalesced retry signal after queue contention.
type PresentWake = handle.PresentWake

// Frame holds a submitted buffer until the window presents it once.
type Frame interface {
	// Present consumes the buffer on the renderer, including on error.
	Present() error
	// TryPresent consumes the buffer on Cocoa's main thread or returns
	// false and arms a retry wake on queue release without waiting.
	TryPresent(PresentWake) (presented bool, err error)
	// TakeFrameLatency transfers a changed wait handle on the renderer.
	// A zero replacement tells the platform to use fallback pacing.
	TakeFrameLatency() (uintptr, bool)
}

// Presenter selects the presentation thread and reports completion once.
type Presenter interface {
	// Present takes ownership on the renderer and calls done exactly once
	// after presentation, independently of queued native setters.
	Present(Frame, func(error))
}
