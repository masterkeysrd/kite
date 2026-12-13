package paint

import (
	"image"
	"image/draw"
	"sync"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/text"
)

type raster struct {
	data    backend.TextureData
	bearing geom.Point
}

// RasterCache shares immutable glyph and image rasters across windows of an app.
// The zero value is an empty cache.
type RasterCache struct {
	mu      sync.Mutex
	entries map[backend.TextureID]raster
}

func (c *RasterCache) get(id backend.TextureID, makeRaster func() raster) raster {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r, ok := c.entries[id]; ok {
		return r
	}
	if c.entries == nil {
		c.entries = make(map[backend.TextureID]raster)
	}
	r := makeRaster()
	c.entries[id] = r
	return r
}

func (p *Painter) define(id backend.TextureID, data backend.TextureData) bool {
	if data.Width == 0 || data.Width > atlasPageSize || data.Height > atlasPageSize {
		return false
	}
	if _, ok := p.defined[id]; !ok {
		p.surf.DefineTexture(id, data)
		p.defined[id] = struct{}{}
	}
	return true
}

func rasterImage(src image.Image) raster {
	b := src.Bounds()
	if b.Empty() || b.Dx() > atlasPageSize || b.Dy() > atlasPageSize {
		return raster{}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return raster{data: backend.TextureData{
		Format: backend.FormatRGBA8, Width: b.Dx(), Height: b.Dy(), Pixels: dst.Pix,
	}}
}

type glyphScale struct {
	ppem, size, phase float32
}

func rasterGlyph(fonts *text.FontRegistry, font text.FontID, glyph uint16, s glyphScale) raster {
	bmp, ok := text.RasterizeGlyph(fonts, font, glyph, s.ppem, s.size, s.phase)
	r := raster{bearing: geom.Point{X: bmp.BearingX, Y: bmp.BearingY}}
	if !ok || bmp.Width <= 0 || bmp.Height <= 0 {
		return r
	}
	format := backend.FormatR8
	if bmp.IsColor {
		format = backend.FormatRGBA8
	}
	r.data = backend.TextureData{
		Format: format, Width: bmp.Width, Height: bmp.Height, Pixels: bmp.Pixels,
	}
	return r
}
