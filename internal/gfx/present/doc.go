// Package present owns the frame state and display-list pool of each backend
// window. Renderer.Compose binds a platform window to its swapchain for both
// native and browser backends. The renderer negotiates transparency in queue
// order and posts capability changes without blocking the window system.
// The platform display source paces tokens while a surface can draw.
// A shown surface without a kept list receives an immediate repaint token.
// Two consecutive missed presents can retry without waiting for a refresh.
// BeginFrame consumes the token. A surface change invalidates an outstanding
// recording by generation; a change during drawing waits as state until
// Presented. No window loop waits for drawing or presentation.
//
// The first recording stays undrawn until show. Both retained and discarded
// recordings define textures on the renderer queue without opening a surface.
// Each device has one atlas: shared across native windows, private to a
// browser canvas. There is no eviction. Pending pixels survive upload errors.
// The renderer applies uploads, resizes and draws in FIFO order. The platform
// presents each submitted buffer and signals completion. A close queues GPU
// teardown after completion, then schedules native closure on the app thread.
package present
