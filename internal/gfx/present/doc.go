// Package present owns the frame state and display-list pool of each backend
// window. A refresh timer issues a token when the surface can accept work.
// BeginFrame consumes the token. A surface change invalidates an outstanding
// recording by generation; a change during drawing waits as state until
// Presented. No window loop waits for drawing or presentation.
//
// The first recording stays undrawn until show. Both retained and discarded
// recordings define textures on the renderer queue without opening a surface.
// The renderer applies uploads, resizes and draws in FIFO order. The platform
// presents each submitted buffer and signals completion. A close queues GPU
// teardown after completion, then schedules native closure on the app thread.
package present
