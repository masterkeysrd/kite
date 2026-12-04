package gpu

// Driver consumes atlas updates and ordered scene commands for a rendering target.
type Driver interface {
	Resize(widthPx, heightPx int, scaleFactor float32) error
	UploadAtlas(uploads []AtlasUpload) error
	Render(scene *Scene) error
	Close() error
}
