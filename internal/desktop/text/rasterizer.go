package text

import (
	"image"
	"math"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

type GlyphBitmap struct {
	Width, Height      int
	BearingX, BearingY float32
	Pixels             []byte
	IsColor            bool
}

func RasterizeGlyph(
	reg *FontRegistry,
	fontID FontID,
	glyphID uint16,
	ppem float32,
) (GlyphBitmap, bool) {
	if reg == nil || !(ppem > 0 && ppem <= 32767) {
		return GlyphBitmap{}, false
	}
	record := reg.lookup(fontID)
	if record == nil {
		return GlyphBitmap{}, false
	}
	var buf sfnt.Buffer
	size := fixed.Int26_6(math.Round(float64(ppem) * 64))
	segments, err := record.outlines.LoadGlyph(&buf, sfnt.GlyphIndex(glyphID), size, nil)
	if err != nil {
		return GlyphBitmap{}, false
	}
	bounds := segments.Bounds()
	left, top := bounds.Min.X.Floor(), bounds.Min.Y.Floor()
	w, h := bounds.Max.X.Ceil()-left, bounds.Max.Y.Ceil()-top
	if w <= 0 || h <= 0 {
		return GlyphBitmap{}, true
	}
	if int64(w)*int64(h) > 16<<20 {
		return GlyphBitmap{}, false
	}
	r := vector.NewRasterizer(w, h)
	point := func(p fixed.Point26_6) (float32, float32) {
		return float32(p.X)/64 - float32(left), float32(p.Y)/64 - float32(top)
	}
	for _, s := range segments {
		x, y := point(s.Args[0])
		switch s.Op {
		case sfnt.SegmentOpMoveTo:
			r.ClosePath()
			r.MoveTo(x, y)
		case sfnt.SegmentOpLineTo:
			r.LineTo(x, y)
		case sfnt.SegmentOpQuadTo:
			x1, y1 := point(s.Args[1])
			r.QuadTo(x, y, x1, y1)
		case sfnt.SegmentOpCubeTo:
			x1, y1 := point(s.Args[1])
			x2, y2 := point(s.Args[2])
			r.CubeTo(x, y, x1, y1, x2, y2)
		}
	}
	r.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	r.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	return GlyphBitmap{
		Width:    w,
		Height:   h,
		BearingX: float32(left),
		BearingY: float32(-top),
		Pixels:   mask.Pix,
	}, true
}
