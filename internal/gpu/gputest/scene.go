package gputest

import (
	"bytes"
	"fmt"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// SceneTextures defines a translucent mask and an opaque image for pixel tests.
func SceneTextures(s *backend.DisplayList) (backend.TextureID, backend.TextureID) {
	glyph, image := backend.GlyphTextureID(1, 2, 3), backend.ImageTextureID(1)
	s.DefineTexture(glyph, backend.TextureData{
		Width: 2, Height: 2, Pixels: bytes.Repeat([]byte{128}, 4),
	})
	s.DefineTexture(image, backend.TextureData{
		Format: backend.FormatRGBA8, Width: 2, Height: 2,
		Pixels: bytes.Repeat([]byte{190, 120, 60, 255}, 4),
	})
	return glyph, image
}

// UploadScene places a test scene on small pages to exercise batch boundaries.
func UploadScene(driver gpu.Driver, scene *backend.DisplayList) error {
	atlas := gpu.NewDeviceAtlas(16)
	atlas.Apply(scene)
	for id, data := range scene.Defines() {
		r, ok := atlas.Resolve(id)
		if !ok || r.Format != data.Format || int(r.Width) != data.Width ||
			int(r.Height) != data.Height {
			return fmt.Errorf("scene texture %v: incorrect placement %+v", id, r)
		}
	}
	return atlas.Upload(driver)
}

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
	glyph := backend.Glyph{Texture: backend.GlyphTextureID(1, 2, 0)}
	mask := backend.TextureData{Width: 8, Height: 14, Pixels: bytes.Repeat([]byte{255}, 8*14)}
	s.DefineTexture(glyph.Texture, mask)
	child.DrawGlyphs(glyph, glyph)
	parent.DrawRect(backend.Rect{Bounds: Rect(4, 6, 10, 10)})
	glyph.Texture = backend.GlyphTextureID(1, 3, 0)
	s.DefineTexture(glyph.Texture, mask)
	parent.DrawGlyphs(glyph)
	id := backend.ImageTextureID(3)
	s.DefineTexture(id, backend.TextureData{
		Format: backend.FormatRGBA8, Width: 1, Height: 1, Pixels: []byte{255, 255, 255, 255},
	})
	s.DrawImage(backend.Image{Bounds: Rect(0, 0, 10, 10), Texture: id})
	return s
}
