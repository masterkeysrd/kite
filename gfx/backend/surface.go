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
// and scale. A surface is not safe for concurrent use.
//
// Drawing never fails and never panics, like the terminal backend's
// Buffer.Set: empty or inverted rectangles, zero-length glyph runs, unknown
// blend modes and draws through an ended layer are dropped.
//
// Every frame starts fully transparent and the backend never fills it: there
// is no clear color. The engine paints the canvas as ordinary rectangles.
//
// # Clips
//
// A clip is a region that limits where drawing shows. Nothing else changes:
// coordinates stay absolute and colors and order are untouched. A clip is not
// a layer, a transform or a scroll offset. [Surface.Clip] returns a
// sub-surface: everything drawn through it, of every kind, shows only inside
// the exact intersection of its clip and every clip above it. There is no
// pop: the clip belongs to the sub-surface, so it can't be left open.
//
// The parent and all sub-surfaces share one frame. Items keep call order
// across all of them, and each item is drawn under the clip of the surface it
// was drawn through. Sub-surfaces are valid until the frame ends. Radii are
// clamped to half the shorter side. NaN or inverted bounds give an empty
// clip, which drops everything drawn through it.
//
// The result is exact, as in CSS nested overflow with border-radius: two
// rounded clips are never merged into one approximate rounded rectangle.
// Backends may merge square clips into one rectangle. Kite's GPU backends
// test up to two rounded clips per draw in the shader; deeper rounded nesting
// is a known limit (the outer clips apply only through [Surface.Bounds]).
//
// # Layers
//
// A layer is a group of draws composited onto what is behind it as one image,
// like a CSS stacking context with opacity or mix-blend-mode.
// [Surface.Layer] returns a sub-surface: everything drawn through it forms
// the group, which is faded by [LayerOptions.Transparency] and combined with
// the backdrop by [LayerOptions.Blend] once, so overlapping children don't
// show through each other. A layer keeps the clip and [Surface.Bounds] of the
// surface it came from.
//
// A group is composited once, so its items are drawn together: a layer ends
// as soon as anything is drawn through its parent or a sibling, and later
// draws through an ended layer (or its sub-surfaces) are dropped.
type Surface interface {
	// Viewport returns the drawable size in logical points and the factor that
	// converts points to device pixels. The factor is never zero or negative.
	Viewport() (geom.Size, float32)
	// Clip returns a sub-surface limited to bounds with rounded corners, on
	// top of the clips of the surface it is called on. Coordinates stay
	// absolute.
	Clip(bounds geom.Rect, radii CornerRadii) Surface
	// Layer returns a sub-surface whose draws are composited as one group
	// with opts. The zero [LayerOptions] has no effect.
	Layer(opts LayerOptions) Surface
	// Bounds returns the bounding rectangle of the surface's clip chain: the
	// intersection of every clip's rectangle, the viewport when there is no
	// clip, empty when nothing can show. Callers cull against it instead of
	// intersecting clips themselves.
	Bounds() geom.Rect
	// DefineTexture provides the immutable pixels for id. Each window defines
	// each texture before its first draw using it, even if another window
	// already defined it. Pixels are borrowed only for this call. Definitions
	// are frame-wide and are not affected by clipping or layer visibility.
	DefineTexture(id TextureID, t TextureData)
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
	// Transparency is how see-through the image is, in [0, 1]: 0 (the zero
	// value) is fully visible and 1 is invisible. NaN is 0.
	Transparency float32
}

// LayerOptions says how a layer's group is composited. The zero value has no
// effect.
type LayerOptions struct {
	// Transparency is how see-through the group is, in [0, 1]: 0 (the zero
	// value) is fully visible and 1 is invisible. It is clamped and NaN is 0.
	// The scale is the inverse of CSS opacity: transparency = 1 - opacity.
	Transparency float32
	// Blend combines the faded group with the backdrop. An unknown mode is
	// [BlendNormal].
	Blend BlendMode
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
