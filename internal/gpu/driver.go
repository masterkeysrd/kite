package gpu

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
)

// PresentWake receives notification after a deferred presentation.
type PresentWake = handle.PresentWake

// Driver owns the GPU device, compiled shaders/pipelines, and GPU texture
// pages. One Driver serves every surface on the same device.
type Driver interface {
	// UploadAtlas binds placements on the GPU goroutine before Draw. It
	// copies borrowed pixels before returning so the caller can reuse them.
	UploadAtlas(atlas *DeviceAtlas, uploads []Upload) error
	// Close releases device resources on the GPU goroutine after all its
	// surfaces have closed. No further driver calls are valid.
	Close() error
}

// Surface is a lightweight per-window or offscreen presentation target
// (swapchain, layer, or render texture) attached to a Driver.
type Surface interface {
	// SupportsTransparent reports on the GPU goroutine whether this target
	// can preserve alpha for the window compositor.
	SupportsTransparent() bool
	// SetTransparent selects alpha preservation for subsequent draws on
	// the GPU goroutine between frames. Unsupported targets stay opaque.
	// Device and opaque-chain failures return an error, not a capability loss.
	SetTransparent(bool) error
	// SetFrameCanvas sets the fill outside the frame on fixed-extent
	// surfaces before Draw on the GPU goroutine. It is a no-op where the
	// platform fills that area (Metal, WebGL and nop).
	SetFrameCanvas(backend.Color)
	// Resize prepares the pixel extent and logical scale for the next Draw
	// on the GPU goroutine after the previous frame has been consumed.
	Resize(widthPx, heightPx int, scaleFactor float32) error
	// Draw submits the list on the GPU goroutine. Each successful draw must
	// be presented exactly once before reusing or closing the surface.
	Draw(list *backend.DisplayList) (DrawnFrame, error)
	// Close releases the target on the GPU goroutine after its last frame
	// is consumed. It leaves other surfaces on the device usable.
	Close() error
}

// DrawnFrame owns the submitted buffer until presentation completes.
type DrawnFrame interface {
	// Present consumes the frame even on error. It runs on the GPU goroutine
	// except on Cocoa, where the main thread uses TryPresent instead.
	Present() error
	// TryPresent attempts presentation on Cocoa's main thread without
	// waiting for the queue lock. False retains the frame and arms a wake
	// on release, including a release racing registration. Retry on the
	// coalesced wake. True consumes the frame even on error.
	TryPresent(PresentWake) (presented bool, err error)
	// TakeFrameLatency transfers a changed wait handle once on the GPU
	// goroutine. Zero with true retires the old handle without replacement.
	TakeFrameLatency() (uintptr, bool)
}
