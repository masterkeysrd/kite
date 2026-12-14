//go:generate go run ../../../tools/gencabi -build darwin -out cabi_gen_darwin.go

// Package cocoa implements native macOS windows and translates AppKit input to Kite events.
//
// # Threads
//
// CADisplayLink runs on the main run loop in common modes. Earlier AppKit
// versions use the Core Video callback thread. Occlusion stops both links.
// The renderer calls Window.Present without waiting. A private queue uses
// a main-thread selector in common modes, including modal panels and event
// tracking. Each frame completes after its Core Animation transaction.
// AppKit window operations run on the main thread. Each window
// posts its events (input, resizes, focus, visibility, occlusion, close requests, state
// changes) to the backend.Inbox it was created with, straight from the AppKit
// callbacks. That includes callbacks inside AppKit's own modal loops (live
// resize, window drag, menu tracking), where PollEvents does not return, so
// hosts keep running while the main thread is stalled. Post never blocks and does
// not wake PollEvents.
//
// Separate common-mode selectors service window commands and presentation.
// Live resize pumps only pending frames in AppKit's transaction for up to
// one screen period. A busy queue leaves the frame pending until the renderer
// signals release. Top-left gravity exposes the window canvas on timeout.
// A view resize reports the new size to the inbox and updates nothing on the
// CAMetalLayer: the layer's drawable size is set by the Metal or Vulkan surface
// from the pixel size of the frame being drawn, on the GPU goroutine.
package cocoa
