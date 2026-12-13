package gpu

import "github.com/masterkeysrd/kite/gfx/backend"

// Driver owns the GPU device, compiled shaders/pipelines, and GPU texture
// pages. One Driver serves every surface on the same device.
type Driver interface {
	// UploadAtlas binds the device's placements and copies borrowed pixels.
	UploadAtlas(atlas *DeviceAtlas, uploads []Upload) error
	Close() error
}

// Surface is a lightweight per-window or offscreen presentation target
// (swapchain, layer, or render texture) attached to a Driver.
type Surface interface {
	Resize(widthPx, heightPx int, scaleFactor float32) error
	Draw(list *backend.DisplayList) (DrawnFrame, error)
	Close() error
}

// DrawnFrame owns the submitted buffer until Present returns. Call Present
// once before drawing, resizing or closing the same surface again.
type DrawnFrame interface {
	Present() error
}
