package gputest

import (
	"slices"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

type FrameSnapshot struct {
	Viewport        geom.Size
	ScaleFactor     float32
	ClearColor      gpu.Color
	Commands        []gpu.Command
	Quads           []gpu.Quad
	Shadows         []gpu.Shadow
	Glyphs          []gpu.GlyphInstance
	Images          []gpu.ImageQuad
	Clips           []gpu.Clip
	BackdropFilters []gpu.BackdropFilterCmd
	Blends          []blend.Mode
}
type ResizeCall struct {
	WidthPx, HeightPx int
	ScaleFactor       float32
}

// Recorder retains independent copies of submitted data until Reset.
type Recorder struct {
	frames  []FrameSnapshot
	uploads []gpu.AtlasUpload
	resizes []ResizeCall
	closed  bool
}

var _ gpu.Driver = (*Recorder)(nil)
var _ gpu.Surface = (*Recorder)(nil)

func (r *Recorder) Resize(widthPx, heightPx int, scaleFactor float32) error {
	r.resizes = append(r.resizes, ResizeCall{widthPx, heightPx, scaleFactor})
	return nil
}
func (r *Recorder) UploadAtlas(uploads []gpu.AtlasUpload) error {
	for _, upload := range uploads {
		upload.Pixels = slices.Clone(upload.Pixels)
		r.uploads = append(r.uploads, upload)
	}
	return nil
}
func (r *Recorder) Render(scene *gpu.Scene) error {
	r.frames = append(r.frames, FrameSnapshot{
		Viewport: scene.Viewport(), ScaleFactor: scene.ScaleFactor(), ClearColor: scene.ClearColor(),
		Commands:        slices.Clone(scene.Commands()),
		Quads:           slices.Clone(scene.Quads()),
		Shadows:         slices.Clone(scene.Shadows()),
		Glyphs:          slices.Clone(scene.Glyphs()),
		Images:          slices.Clone(scene.Images()),
		Clips:           slices.Clone(scene.Clips()),
		BackdropFilters: slices.Clone(scene.BackdropFilters()),
		Blends:          slices.Clone(scene.Blends()),
	})
	return nil
}
func (r *Recorder) Close() error               { r.closed = true; return nil }
func (r *Recorder) Uploads() []gpu.AtlasUpload { return r.uploads }
func (r *Recorder) Resizes() []ResizeCall      { return r.resizes }
func (r *Recorder) FrameCount() int            { return len(r.frames) }
func (r *Recorder) LastFrame() (FrameSnapshot, bool) {
	if len(r.frames) == 0 {
		return FrameSnapshot{}, false
	}
	return r.frames[len(r.frames)-1], true
}
func (r *Recorder) Closed() bool { return r.closed }
func (r *Recorder) Reset()       { *r = Recorder{} }
