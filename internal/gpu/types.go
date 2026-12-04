package gpu

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/geom"
)

// Color stores normalized, straight-alpha channels unless explicitly premultiplied.
type Color struct{ R, G, B, A float32 }

func RGBA8(r, g, b, a uint8) Color {
	return Color{float32(r) / 255, float32(g) / 255, float32(b) / 255, float32(a) / 255}
}
func ColorFromStd(c color.Color) Color {
	v := color.NRGBA64Model.Convert(c).(color.NRGBA64)
	return Color{float32(v.R) / 65535, float32(v.G) / 65535, float32(v.B) / 65535, float32(v.A) / 65535}
}
func (c Color) WithAlpha(alpha float32) Color { c.A = min(1, max(0, alpha)); return c }
func (c Color) Premultiplied() Color          { return Color{c.R * c.A, c.G * c.A, c.B * c.A, c.A} }
func (c Color) IsTransparent() bool           { return c.A <= 0 }

type CornerRadii struct{ TopLeft, TopRight, BottomRight, BottomLeft float32 }

func UniformRadii(r float32) CornerRadii { return CornerRadii{r, r, r, r} }
func (r CornerRadii) Clamp(maxRadius float32) CornerRadii {
	clamp := func(v float32) float32 { return max(0, min(v, maxRadius)) }
	return CornerRadii{clamp(r.TopLeft), clamp(r.TopRight), clamp(r.BottomRight), clamp(r.BottomLeft)}
}
func (r CornerRadii) IsZero() bool { return r == (CornerRadii{}) }

type BorderWidths struct{ Top, Right, Bottom, Left float32 }

func UniformBorder(w float32) BorderWidths { return BorderWidths{w, w, w, w} }
func (b BorderWidths) IsZero() bool        { return b == (BorderWidths{}) }

type Clip struct {
	Bounds geom.Rect
	Radii  CornerRadii
}

func newClip(bounds geom.Rect, radii CornerRadii) Clip {
	return Clip{bounds, radii.Clamp(min(bounds.Size.Width, bounds.Size.Height) / 2)}
}
func (c Clip) Intersect(bounds geom.Rect, radii CornerRadii) Clip {
	return newClip(c.Bounds.Intersect(bounds), radii)
}
