package backend

import "github.com/masterkeysrd/kite/core/geom"

// Surface is what the app draws one frame into, like the terminal backend's
// Surface. [Window.BeginFrame] hands one out. It belongs to the app only until
// [Window.EndFrame]: after that the backend may still be reading it (on
// another goroutine, or the GPU) or may hand it out again, so the app must not
// keep or touch it. How the surface stores or draws the commands is the
// backend's business: record them and draw later (Kite's backends, pooled and
// pipelined), or draw immediately.
//
// Coordinates are logical points; [Surface.Viewport] gives the frame's size
// and scale. Commands apply in call order. A surface is not safe for
// concurrent use.
//
// Drawing never fails and never panics, like the terminal backend's
// Buffer.Set: empty or inverted rectangles, zero-length glyph runs, unknown
// blend modes and unbalanced pops are dropped.
type Surface interface {
	// Viewport returns the drawable size in logical points and the factor that
	// converts points to device pixels. The factor is never zero or negative.
	Viewport() (geom.Size, float32)
	// SetClearColor sets the color the frame is cleared to before any command
	// runs.
	SetClearColor(Color)
	// PushClip limits every item that follows, of every kind (rectangles,
	// shadows, glyphs, images and backdrop filters alike), to bounds with
	// rounded corners, until the matching PopClip. Clips nest by
	// intersection: an item is limited to the overlap of all open clips.
	//
	// The backend applies clips per pixel and rounded radii are exact: a
	// plain rectangle may use a scissor, a rounded one a stencil or shader
	// mask. The engine decides what is clipped and skips items that lie
	// entirely outside the clip, so the backend need not cull them.
	PushClip(bounds geom.Rect, radii CornerRadii)
	// PopClip ends the innermost clip opened by PushClip. A PopClip with no
	// open clip is ignored.
	PopClip()
	// PushBlend composites the commands that follow with mode until the
	// matching PopBlend.
	PushBlend(BlendMode)
	// PopBlend ends the innermost blend mode. It does nothing when none is
	// active.
	PopBlend()
	// DrawRect draws a rectangle.
	DrawRect(Rect)
	// DrawShadow draws a blurred drop shadow.
	DrawShadow(Shadow)
	// DrawGlyphs draws one glyph run. The glyphs are copied; the slice is not
	// kept after the call. It does nothing for an empty run.
	DrawGlyphs(glyphs ...Glyph)
	// DrawImage draws an image from the app-wide textures.
	DrawImage(Image)
	// DrawBackdropFilter filters what is already drawn behind a rectangle.
	DrawBackdropFilter(BackdropFilter)
}

// Rect is a filled, optionally bordered and rounded rectangle. Bounds is in
// logical points.
type Rect struct {
	// Bounds is the border box.
	Bounds geom.Rect
	// Background fills the box inside the border.
	Background Color
	// BorderColor paints the border edges.
	BorderColor Color
	// BorderWidths is the width of each border edge.
	BorderWidths BorderWidths
	// CornerRadii rounds the corners of Bounds.
	CornerRadii CornerRadii
}

// Shadow is a blurred drop shadow drawn behind a box. Lengths are in logical
// points.
type Shadow struct {
	// Bounds is the box that casts the shadow, before Offset and spread.
	Bounds geom.Rect
	// Offset moves the shadow relative to Bounds.
	Offset geom.Point
	// BlurRadius is the blur extent; SpreadRadius grows the shadow shape.
	BlurRadius, SpreadRadius float32
	// CornerRadii rounds the corners of the cast box.
	CornerRadii CornerRadii
	// Color is the shadow color.
	Color Color
}

// Glyph is one text glyph drawn from a texture region.
type Glyph struct {
	// Bounds is where the glyph is drawn, in logical points.
	Bounds geom.Rect
	// Region is the glyph's pixels in the app-wide textures.
	Region TextureRegion
	// Color tints coverage glyphs; it is ignored for color glyphs.
	Color Color
	// IsColor marks a glyph whose pixels already carry color.
	IsColor bool
}

// Image is a textured, optionally rounded and tinted rectangle.
type Image struct {
	// Bounds is where the image is drawn, in logical points.
	Bounds geom.Rect
	// Region is the image's pixels in the app-wide textures.
	Region TextureRegion
	// CornerRadii rounds the corners of Bounds.
	CornerRadii CornerRadii
	// Tint multiplies the sampled color.
	Tint Color
	// Opacity multiplies the alpha, in [0, 1].
	Opacity float32
}

// BackdropFilter filters what is already drawn behind a rectangle.
type BackdropFilter struct {
	// Bounds is the filtered area, in logical points.
	Bounds geom.Rect
	// CornerRadii rounds the corners of Bounds.
	CornerRadii CornerRadii
	// BlurRadius is the Gaussian blur radius in logical points.
	BlurRadius float32
	// Matrix is a 4x5 row-major color matrix, used when HasMatrix is set.
	Matrix [20]float32
	// HasMatrix reports whether Matrix applies.
	HasMatrix bool
}
