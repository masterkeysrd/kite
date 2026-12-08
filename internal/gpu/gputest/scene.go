package gputest

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Rect constructs a geom.Rect from origin (x, y) and size (w, h).
func Rect(x, y, w, h float32) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
}

// MixedScene builds a small representative scene containing shadows, nested
// rounded clips, quads, multi-page glyphs, and an RGBA8 image quad.
func MixedScene() *gpu.Scene {
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 100, Height: 80}, 2)
	s.DrawShadow(gpu.Shadow{
		Bounds:       Rect(5, 7, 20, 30),
		Offset:       geom.Point{X: 3, Y: 4},
		BlurRadius:   2,
		SpreadRadius: 1,
	})
	s.PushClip(Rect(2, 4, 24, 20), gpu.UniformRadii(3))
	s.DrawQuad(gpu.Quad{})
	s.PushClip(Rect(12, 14, 24, 20), gpu.UniformRadii(1))
	glyph := gpu.GlyphInstance{Region: gpu.AtlasRegion{Page: 2, Width: 8, Height: 14}}
	s.DrawGlyphs(glyph, glyph)
	s.PopClip()
	s.DrawQuad(gpu.Quad{})
	glyph.Region.Page++
	s.DrawGlyphs(glyph)
	s.PopClip()
	s.DrawImage(gpu.ImageQuad{Region: gpu.AtlasRegion{Format: gpu.FormatRGBA8, Page: 3}})
	return s
}
