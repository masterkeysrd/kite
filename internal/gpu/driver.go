package gpu

// Driver owns the GPU device, compiled shaders/pipelines, and GPU atlas textures.
// One Driver serves all Surfaces in an application.
type Driver interface {
	UploadAtlas(uploads []AtlasUpload) error
	Close() error
}

// Surface is a lightweight per-window or offscreen presentation target
// (swapchain, layer, or render texture) attached to a Driver.
type Surface interface {
	Resize(widthPx, heightPx int, scaleFactor float32) error
	Render(scene *Scene) error
	Close() error
}
