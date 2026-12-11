package backend

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/geom"
)

// Color is an RGBA color with normalized channels in [0, 1]. Unless a method
// says otherwise the alpha is straight (not premultiplied).
type Color struct{ R, G, B, A float32 }

// RGBA8 returns the Color for 8-bit straight-alpha channels.
func RGBA8(r, g, b, a uint8) Color {
	return Color{float32(r) / 255, float32(g) / 255, float32(b) / 255, float32(a) / 255}
}

// ColorFromStd converts any [color.Color] to a straight-alpha Color.
func ColorFromStd(c color.Color) Color {
	v := color.NRGBA64Model.Convert(c).(color.NRGBA64)
	return Color{
		float32(v.R) / 65535,
		float32(v.G) / 65535,
		float32(v.B) / 65535,
		float32(v.A) / 65535,
	}
}

// WithAlpha returns c with its alpha replaced by alpha, clamped to [0, 1].
func (c Color) WithAlpha(alpha float32) Color { c.A = min(1, max(0, alpha)); return c }

// Premultiplied returns c with its color channels multiplied by its alpha.
func (c Color) Premultiplied() Color { return Color{c.R * c.A, c.G * c.A, c.B * c.A, c.A} }

// IsTransparent reports whether c is fully transparent.
func (c Color) IsTransparent() bool { return c.A <= 0 }

// CornerRadii holds the radius of each corner of a rounded rectangle, in
// logical points.
type CornerRadii struct{ TopLeft, TopRight, BottomRight, BottomLeft float32 }

// UniformRadii returns radii with every corner set to r.
func UniformRadii(r float32) CornerRadii { return CornerRadii{r, r, r, r} }

// Clamp limits every radius to [0, maxRadius].
func (r CornerRadii) Clamp(maxRadius float32) CornerRadii {
	clamp := func(v float32) float32 { return max(0, min(v, maxRadius)) }
	return CornerRadii{
		clamp(r.TopLeft),
		clamp(r.TopRight),
		clamp(r.BottomRight),
		clamp(r.BottomLeft),
	}
}

// IsZero reports whether every corner is square.
func (r CornerRadii) IsZero() bool { return r == (CornerRadii{}) }

// BorderWidths holds the width of each border edge, in logical points.
type BorderWidths struct{ Top, Right, Bottom, Left float32 }

// UniformBorder returns widths with every edge set to w.
func UniformBorder(w float32) BorderWidths { return BorderWidths{w, w, w, w} }

// IsZero reports whether every edge has no width.
func (b BorderWidths) IsZero() bool { return b == (BorderWidths{}) }

// Clip is a rounded-rectangle clip region in logical points.
type Clip struct {
	// Bounds is the clipped rectangle.
	Bounds geom.Rect
	// Radii rounds the corners of Bounds.
	Radii CornerRadii
}

// NewClip returns the clip of bounds with radii limited to half the shorter
// side, so corners never overlap.
func NewClip(bounds geom.Rect, radii CornerRadii) Clip {
	return Clip{bounds, radii.Clamp(min(bounds.Size.Width, bounds.Size.Height) / 2)}
}

// Intersect returns the clip of bounds with radii, restricted to c.Bounds.
func (c Clip) Intersect(bounds geom.Rect, radii CornerRadii) Clip {
	return NewClip(c.Bounds.Intersect(bounds), radii)
}
