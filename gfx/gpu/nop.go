package gpu

// NopDriver is a [Driver] that accepts every upload and draws nothing. It
// backs headless engines and fake platforms.
type NopDriver struct{}

var _ Driver = NopDriver{}

// UploadAtlas discards the uploads.
func (NopDriver) UploadAtlas([]AtlasUpload) error { return nil }

// Close does nothing.
func (NopDriver) Close() error { return nil }

// NopSurface is a [Surface] that presents nothing.
type NopSurface struct{}

var _ Surface = NopSurface{}

// Resize does nothing.
func (NopSurface) Resize(int, int, float32) error { return nil }

// Render discards the scene.
func (NopSurface) Render(*Scene) error { return nil }

// Close does nothing.
func (NopSurface) Close() error { return nil }
