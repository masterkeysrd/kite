package gputest

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// Rect constructs a geom.Rect from origin (x, y) and size (w, h).
func Rect(x, y, w, h float32) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
}

// MixedScene builds a small representative scene containing shadows, nested
// rounded clips, quads, multi-page glyphs, and an RGBA8 image quad.
func MixedScene() *backend.DisplayList {
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 100, Height: 80}, 2)
	s.DrawShadow(backend.Shadow{
		Bounds:       Rect(5, 7, 20, 30),
		Offset:       geom.Point{X: 3, Y: 4},
		BlurRadius:   2,
		SpreadRadius: 1,
	})
	parent := s.Clip(Rect(2, 4, 24, 20), backend.UniformRadii(3))
	parent.DrawRect(backend.Rect{Bounds: Rect(4, 6, 10, 10)})
	child := parent.Clip(Rect(12, 14, 24, 20), backend.UniformRadii(1))
	glyph := backend.Glyph{Region: backend.TextureRegion{Page: 2, Width: 8, Height: 14}}
	child.DrawGlyphs(glyph, glyph)
	parent.DrawRect(backend.Rect{Bounds: Rect(4, 6, 10, 10)})
	glyph.Region.Page++
	parent.DrawGlyphs(glyph)
	s.DrawImage(backend.Image{
		Bounds: Rect(0, 0, 10, 10),
		Region: backend.TextureRegion{Format: backend.FormatRGBA8, Page: 3},
	})
	return s
}
