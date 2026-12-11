// Package present is the frame glue shared by the Kite GFX backends
// (gfx/backend/skyglow and gfx/backend/web).
//
// A [Renderer] owns the shared GPU driver of a backend and the [Swapchain] of
// every window. A backend window embeds its platform window and a Swapchain:
// BeginFrame hands out a pooled backend.DisplayList sized to the window,
// EndFrame draws it through the driver surface, creating the surface on the
// first frame and resizing it when the pixel size changes, and every finished
// frame is reported as a backend.RawFrameEvent. Texture uploads that arrive
// before the first surface exists are kept until it does, because Linux and
// the browser create their driver together with the first surface.
//
// [WindowHasAlpha] and [NativeSurface] are the helpers drivers use to open one
// surface per window from the native surface kinds of internal/gfx/handle.
package present
