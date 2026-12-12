// Package present is the frame glue shared by the Kite GFX backends
// (gfx/backend/skyglow and gfx/backend/web).
//
// Three kinds of goroutine meet here. The main thread owns the native windows.
// Each window's frame-loop goroutine records frames: BeginFrame hands out a
// pooled backend.DisplayList whose viewport the caller sets, and EndFrame
// queues it and returns. One GPU goroutine per [Renderer] is the only code that
// touches the GPU driver and every surface: it opens a window's surface on its
// first frame, resizes it from the frame's viewport, renders, runs the
// swapchain's OnPresented hook and posts a backend.RawFrameEvent to the window's
// inbox. Texture uploads go through the same FIFO queue, so an upload queued
// before a frame is applied before it, and neither EndFrame nor UploadTextures
// ever waits for the GPU. Uploads that arrive before the first surface exists
// are kept until it does, because Linux and the browser create their driver
// together with the first surface. A render or upload error is returned once by
// the next EndFrame of the window.
//
// Frame-local texture definitions are applied even when the window cannot
// draw. Placement belongs to the device: windows bound to a shared driver
// share one atlas; separately bound devices each get their own. Only the
// not-yet-uploaded pixels are retained. The next drawn frame on that device
// opens its surface, uploads those pixels and then renders. There is no
// eviction yet and no full CPU copy of atlas pages.
//
// A window takes a frame only while it is shown. A swapchain starts hidden;
// Observe wraps the platform window's inbox so each backend.RawVisibilityEvent
// calls SetShown. A window that also cannot take a buffer (a Wayland surface
// without a role or before its first configure) calls SetReady(false). While the
// window is not shown and ready the GPU goroutine drops the frames it ends
// without opening or touching the surface, returns their lists to the pool and
// still posts the frame done event, so pacing never stalls and the GPU goroutine
// never presents to a window the OS does not draw (a hidden CAMetalLayer blocks
// in nextDrawable). Each transition to shown and ready posts one
// backend.RawExposeEvent and the host repaints everything.
//
// Release and Renderer.Close queue the surface and driver teardown behind the
// frames already queued and wait for it.
//
// [WindowHasAlpha] and [NativeSurface] are the helpers drivers use to open one
// surface per window from the native surface kinds of internal/gfx/handle.
package present
