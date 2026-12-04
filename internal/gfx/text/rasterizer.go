package text

import (
	"image"
	"math"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/vector"
)

type GlyphBitmap struct {
	Width    int
	Height   int
	BearingX float32
	BearingY float32
	Pixels   []byte
	IsColor  bool
}

func RasterizeGlyph(reg *FontRegistry, fontID FontID, glyphID uint16, ppem, opticalSize, subpixelX float32) (GlyphBitmap, bool) {
	if reg == nil || !(ppem > 0 && ppem <= 32767) || !(subpixelX >= 0 && subpixelX < 1) {
		return GlyphBitmap{}, false
	}
	record := reg.lookup(fontID)
	if record == nil {
		return GlyphBitmap{}, false
	}
	record.rasterMu.Lock()
	defer record.rasterMu.Unlock()
	if hinted := record.hintedFont(); hinted != nil {
		if bitmap, ok := hinted.rasterize(glyphID, ppem, subpixelX); ok {
			return bitmap, true
		}
	}
	return record.rasterizeOutline(glyphID, ppem, opticalSize, subpixelX)
}

func (record *fontRecord) rasterizeOutline(glyphID uint16, ppem, opticalSize, subpixelX float32) (GlyphBitmap, bool) {
	if record.rasterFace == nil || record.rasterSize != opticalSize {
		record.rasterFace = record.newFace(opticalSize)
		record.rasterSize = opticalSize
	}
	face := record.rasterFace
	outline, ok := face.GlyphData(font.GID(glyphID)).(font.GlyphOutline)
	if !ok || len(outline.Segments) == 0 {
		return GlyphBitmap{}, ok
	}
	scale := ppem / float32(face.Upem())
	first := outline.Segments[0].Args[0]
	minX, maxX := first.X, first.X
	minY, maxY := first.Y, first.Y
	for _, segment := range outline.Segments {
		for _, point := range segment.ArgsSlice() {
			minX, maxX = min(minX, point.X), max(maxX, point.X)
			minY, maxY = min(minY, point.Y), max(maxY, point.Y)
		}
	}
	return rasterGlyphMask(minX*scale, minY*scale, maxX*scale, maxY*scale, subpixelX,
		func(raster *vector.Rasterizer, left, top float32) {
			pixel := func(point font.SegmentPoint) (float32, float32) {
				return point.X*scale + subpixelX - left, -point.Y*scale - top
			}
			for _, segment := range outline.Segments {
				x, y := pixel(segment.Args[0])
				switch segment.Op {
				case ot.SegmentOpMoveTo:
					raster.ClosePath()
					raster.MoveTo(x, y)
				case ot.SegmentOpLineTo:
					raster.LineTo(x, y)
				case ot.SegmentOpQuadTo:
					x1, y1 := pixel(segment.Args[1])
					raster.QuadTo(x, y, x1, y1)
				case ot.SegmentOpCubeTo:
					x1, y1 := pixel(segment.Args[1])
					x2, y2 := pixel(segment.Args[2])
					raster.CubeTo(x, y, x1, y1, x2, y2)
				}
			}
			raster.ClosePath()
		})
}

func rasterGlyphMask(minX, minY, maxX, maxY, subpixelX float32, draw func(*vector.Rasterizer, float32, float32)) (GlyphBitmap, bool) {
	left := int(math.Floor(float64(minX+subpixelX))) - 1
	top := int(math.Floor(float64(-maxY))) - 1
	width := int(math.Ceil(float64(maxX+subpixelX))) + 1 - left
	height := int(math.Ceil(float64(-minY))) + 1 - top
	if width <= 0 || height <= 0 || int64(width)*int64(height) > 16<<20 {
		return GlyphBitmap{}, false
	}
	raster := vector.NewRasterizer(width, height)
	draw(raster, float32(left), float32(top))
	mask := image.NewAlpha(image.Rect(0, 0, width, height))
	raster.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	return GlyphBitmap{
		Width:    width,
		Height:   height,
		BearingX: float32(left),
		BearingY: float32(-top),
		Pixels:   mask.Pix,
	}, true
}
