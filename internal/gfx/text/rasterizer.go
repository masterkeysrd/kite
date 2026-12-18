package text

import (
	"bytes"
	"image"
	"image/color"
	stddraw "image/draw"
	"image/jpeg"
	"image/png"
	"math"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/tiff"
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
	if record == nil || (record.numGlyphs > 0 && int(glyphID) >= record.numGlyphs) {
		return GlyphBitmap{}, false
	}
	record.rasterMu.Lock()
	defer record.rasterMu.Unlock()
	if nativeRasterizerEnabled() {
		if nf := record.ensureNativeFace(); nf != nil {
			if bmp, ok := nf.Rasterize(glyphID, ppem, opticalSize, subpixelX, record.isColor); ok {
				return bmp, true
			}
		}
	}
	if !record.isColor && (opticalSize <= 0 || ppem/opticalSize < 1.75) {
		if hinted := record.hintedFont(); hinted != nil {
			if bitmap, ok := hinted.rasterize(glyphID, ppem, subpixelX); ok {
				return bitmap, true
			}
		}
	}
	return record.rasterize(glyphID, ppem, opticalSize, subpixelX)
}

func (record *fontRecord) ensureRasterFace(opticalSize float32) *font.Face {
	if record.rasterFace == nil || record.rasterSize != opticalSize {
		record.rasterFace = record.newRasterFace(opticalSize)
		record.rasterSize = opticalSize
	}
	return record.rasterFace
}

func (record *fontRecord) rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32) (GlyphBitmap, bool) {
	face := record.ensureRasterFace(opticalSize)
	if record.isColor || len(record.font.BitmapSizes()) > 0 {
		// Request a strike at least 2x the target ppem so sbix/CBDT bitmaps (whose
		// graphic bounds often exceed 1.0x em) are always downscaled from a crisp
		// high-resolution strike rather than upscaled from a small strike.
		reqPpem := uint16(min(max(int(math.Ceil(float64(ppem*2))), 1), math.MaxUint16))
		if curX, curY := face.Ppem(); curX != reqPpem || curY != reqPpem {
			face.SetPpem(reqPpem, reqPpem)
		}
	}
	gid := font.GID(glyphID)
	switch data := face.GlyphData(gid).(type) {
	case font.GlyphColor:
		if bmp, ok := rasterizeColorGlyph(face, gid, data, ppem, subpixelX); ok {
			return bmp, true
		}
		if outline, ok := face.GlyphDataOutline(gid); ok {
			return rasterizeOutlineSegments(face, outline, ppem, subpixelX)
		}
		return GlyphBitmap{}, false
	case font.GlyphBitmap:
		if bmp, ok := rasterizeBitmapGlyph(face, gid, data, ppem); ok {
			return bmp, true
		}
		if data.Outline != nil {
			return rasterizeOutlineSegments(face, *data.Outline, ppem, subpixelX)
		}
		return GlyphBitmap{}, false
	case font.GlyphSVG:
		if len(data.Outline.Segments) > 0 {
			return rasterizeOutlineSegments(face, data.Outline, ppem, subpixelX)
		}
		return GlyphBitmap{}, false
	case font.GlyphOutline:
		return rasterizeOutlineSegments(face, data, ppem, subpixelX)
	default:
		return GlyphBitmap{}, false
	}
}

func (record *fontRecord) rasterizeOutline(glyphID uint16, ppem, opticalSize, subpixelX float32) (GlyphBitmap, bool) {
	face := record.ensureRasterFace(opticalSize)
	outline, ok := face.GlyphDataOutline(font.GID(glyphID))
	if !ok {
		return GlyphBitmap{}, false
	}
	return rasterizeOutlineSegments(face, outline, ppem, subpixelX)
}

func rasterizeOutlineSegments(face *font.Face, outline font.GlyphOutline, ppem, subpixelX float32) (GlyphBitmap, bool) {
	if len(outline.Segments) == 0 {
		return GlyphBitmap{}, true
	}
	scale := ppem / float32(face.Upem())
	minX, minY, maxX, maxY := outlineBounds(outline.Segments)
	return rasterGlyphMask(minX*scale, minY*scale, maxX*scale, maxY*scale, subpixelX,
		func(raster *vector.Rasterizer, left, top float32) {
			traceOutlineSegments(raster, outline.Segments, scale, subpixelX, left, top)
		})
}

func outlineBounds(segments []font.Segment) (minX, minY, maxX, maxY float32) {
	first := segments[0].Args[0]
	minX, maxX = first.X, first.X
	minY, maxY = first.Y, first.Y
	for _, segment := range segments {
		for _, point := range segment.ArgsSlice() {
			minX, maxX = min(minX, point.X), max(maxX, point.X)
			minY, maxY = min(minY, point.Y), max(maxY, point.Y)
		}
	}
	return minX, minY, maxX, maxY
}

func traceOutlineSegments(raster *vector.Rasterizer, segments []font.Segment, scale, subpixelX, left, top float32) {
	pixel := func(point font.SegmentPoint) (float32, float32) {
		return point.X*scale + subpixelX - left, -point.Y*scale - top
	}
	for _, segment := range segments {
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

func rasterizeColorGlyph(face *font.Face, gid font.GID, data font.GlyphColor, ppem, subpixelX float32) (GlyphBitmap, bool) {
	layers, ok := data.Paint.(tables.PaintColrLayersResolved)
	if !ok {
		return rasterizeCOLRv1Glyph(face, gid, data.Paint, ppem, subpixelX)
	}
	if len(layers) == 0 || len(face.CPAL) == 0 {
		return GlyphBitmap{}, false
	}
	palette := face.CPAL[0]
	type resolvedLayer struct {
		segments []font.Segment
		rgba     color.NRGBA
	}
	resolved := make([]resolvedLayer, 0, len(layers))
	var minX, minY, maxX, maxY float32
	hasBounds := false
	for _, layer := range layers {
		outline, ok := face.GlyphDataOutline(font.GID(layer.GlyphID))
		if !ok || len(outline.Segments) == 0 {
			continue
		}
		var col color.NRGBA
		if layer.PaletteIndex == 0xFFFF {
			col = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
		} else if int(layer.PaletteIndex) < len(palette) {
			rec := palette[layer.PaletteIndex]
			col = color.NRGBA{R: rec.Red, G: rec.Green, B: rec.Blue, A: rec.Alpha}
		} else {
			continue
		}
		lx0, ly0, lx1, ly1 := outlineBounds(outline.Segments)
		if !hasBounds {
			minX, minY, maxX, maxY = lx0, ly0, lx1, ly1
			hasBounds = true
		} else {
			minX, minY = min(minX, lx0), min(minY, ly0)
			maxX, maxY = max(maxX, lx1), max(maxY, ly1)
		}
		resolved = append(resolved, resolvedLayer{segments: outline.Segments, rgba: col})
	}
	if !hasBounds {
		return GlyphBitmap{}, false
	}
	scale := ppem / float32(face.Upem())
	left := int(math.Floor(float64(minX*scale+subpixelX))) - 1
	top := int(math.Floor(float64(-maxY*scale))) - 1
	width := int(math.Ceil(float64(maxX*scale+subpixelX))) + 1 - left
	height := int(math.Ceil(float64(-minY*scale))) + 1 - top
	if width <= 0 || height <= 0 || int64(width)*int64(height) > 4<<20 {
		return GlyphBitmap{}, false
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	raster := vector.NewRasterizer(width, height)
	for _, layer := range resolved {
		raster.Reset(width, height)
		traceOutlineSegments(raster, layer.segments, scale, subpixelX, float32(left), float32(top))
		raster.Draw(canvas, canvas.Bounds(), image.NewUniform(layer.rgba), image.Point{})
	}
	return GlyphBitmap{
		Width:    width,
		Height:   height,
		BearingX: float32(left),
		BearingY: float32(-top),
		Pixels:   premulToStraightRGBA(canvas.Pix),
		IsColor:  true,
	}, true
}

func rasterizeBitmapGlyph(face *font.Face, gid font.GID, data font.GlyphBitmap, ppem float32) (GlyphBitmap, bool) {
	switch data.Format {
	case font.PNG, font.JPG, font.TIFF:
		return rasterizeColorBitmap(face, gid, data, ppem)
	case font.BlackAndWhite, font.BlackAndWhiteByteAligned:
		return rasterizeMonoBitmap(face, gid, data, ppem)
	default:
		return GlyphBitmap{}, false
	}
}

func rasterizeColorBitmap(face *font.Face, gid font.GID, data font.GlyphBitmap, ppem float32) (GlyphBitmap, bool) {
	var (
		img image.Image
		err error
	)
	switch data.Format {
	case font.PNG:
		img, err = png.Decode(bytes.NewReader(data.Data))
	case font.JPG:
		img, err = jpeg.Decode(bytes.NewReader(data.Data))
	case font.TIFF:
		img, err = tiff.Decode(bytes.NewReader(data.Data))
	default:
		return GlyphBitmap{}, false
	}
	if err != nil {
		return GlyphBitmap{}, false
	}
	srcB := img.Bounds()
	srcW, srcH := srcB.Dx(), srcB.Dy()
	if srcW <= 0 || srcH <= 0 {
		return GlyphBitmap{}, false
	}
	targetW, targetH, bearingX, bearingY := bitmapTargetMetrics(face, gid, srcW, srcH, ppem)
	if targetW <= 0 || targetH <= 0 || int64(targetW)*int64(targetH) > 4<<20 {
		return GlyphBitmap{}, false
	}
	var pixels []byte
	if srcW == targetW && srcH == targetH {
		dst := image.NewNRGBA(image.Rect(0, 0, targetW, targetH))
		stddraw.Draw(dst, dst.Bounds(), img, srcB.Min, stddraw.Src)
		pixels = dst.Pix
	} else {
		scaled := scaleColorBitmap(img, srcB, targetW, targetH)
		pixels = premulToStraightRGBA(scaled.Pix)
	}
	return GlyphBitmap{
		Width:    targetW,
		Height:   targetH,
		BearingX: bearingX,
		BearingY: bearingY,
		Pixels:   pixels,
		IsColor:  true,
	}, true
}

func rasterizeMonoBitmap(face *font.Face, gid font.GID, data font.GlyphBitmap, ppem float32) (GlyphBitmap, bool) {
	if data.Width <= 0 || data.Height <= 0 {
		return GlyphBitmap{}, false
	}
	src := image.NewAlpha(image.Rect(0, 0, data.Width, data.Height))
	if data.Format == font.BlackAndWhiteByteAligned {
		stride := (data.Width + 7) / 8
		if len(data.Data) < stride*data.Height {
			return GlyphBitmap{}, false
		}
		for y := range data.Height {
			row := data.Data[y*stride:]
			for x := range data.Width {
				if (row[x>>3]>>uint(7-(x&7)))&1 != 0 {
					src.Pix[y*data.Width+x] = 0xFF
				}
			}
		}
	} else {
		if len(data.Data)*8 < data.Width*data.Height {
			return GlyphBitmap{}, false
		}
		for y := range data.Height {
			for x := range data.Width {
				bit := y*data.Width + x
				if (data.Data[bit>>3]>>uint(7-(bit&7)))&1 != 0 {
					src.Pix[bit] = 0xFF
				}
			}
		}
	}
	targetW, targetH, bearingX, bearingY := bitmapTargetMetrics(face, gid, data.Width, data.Height, ppem)
	if targetW <= 0 || targetH <= 0 || int64(targetW)*int64(targetH) > 16<<20 {
		return GlyphBitmap{}, false
	}
	pixels := src.Pix
	if targetW != data.Width || targetH != data.Height {
		dst := image.NewAlpha(image.Rect(0, 0, targetW, targetH))
		xdraw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		pixels = dst.Pix
	}
	return GlyphBitmap{
		Width:    targetW,
		Height:   targetH,
		BearingX: bearingX,
		BearingY: bearingY,
		Pixels:   pixels,
		IsColor:  false,
	}, true
}

func bitmapTargetMetrics(face *font.Face, gid font.GID, srcW, srcH int, ppem float32) (width, height int, bearingX, bearingY float32) {
	if upem := face.Upem(); upem > 0 {
		if ext, ok := face.GlyphExtents(gid); ok && ext.Width > 0 && -ext.Height > 0 {
			scale := ppem / float32(upem)
			width = max(1, int(math.Round(float64(ext.Width*scale))))
			height = max(1, int(math.Round(float64(-ext.Height*scale))))
			bearingX = float32(math.Round(float64(ext.XBearing * scale)))
			bearingY = float32(math.Round(float64(ext.YBearing * scale)))

			if math.Abs(float64(ext.YBearing+ext.Height)) < 0.5 {
				bearingY = bitmapBaseline(face, height, bearingY)
			}
			return width, height, bearingX, bearingY
		}
	}
	height = max(1, int(math.Round(float64(ppem))))
	width = max(1, int(math.Round(float64(ppem)*float64(srcW)/float64(srcH))))
	bearingX = 0
	bearingY = float32(math.Round(float64(height) * 0.80))
	return width, height, bearingX, bearingY
}

// scaleColorBitmap resamples a color glyph image cleanly into targetW x targetH
// premultiplied RGBA. Large downscales (> 2x) step down progressively in halves
// before a final Catmull-Rom pass to avoid aliasing and pixelation.
func scaleColorBitmap(src image.Image, srcRect image.Rectangle, targetW, targetH int) *image.RGBA {
	cur := src
	curRect := srcRect
	for curRect.Dx() > targetW*2 || curRect.Dy() > targetH*2 {
		nextW := max(targetW, (curRect.Dx()+1)/2)
		nextH := max(targetH, (curRect.Dy()+1)/2)
		mid := image.NewRGBA(image.Rect(0, 0, nextW, nextH))
		xdraw.BiLinear.Scale(mid, mid.Bounds(), cur, curRect, xdraw.Src, nil)
		cur = mid
		curRect = mid.Bounds()
	}
	dst := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), cur, curRect, xdraw.Src, nil)
	return dst
}

// premulToStraightRGBA un-premultiplies RGBA bytes in place to straight NRGBA,
// matching the FormatRGBA8 convention expected by the GPU shaders.
func premulToStraightRGBA(pix []byte) []byte {
	for i := 0; i+3 < len(pix); i += 4 {
		a := uint32(pix[i+3])
		if a == 0 {
			pix[i], pix[i+1], pix[i+2] = 0, 0, 0
		} else if a < 255 {
			pix[i] = byte(min((uint32(pix[i])*255+a/2)/a, 255))
			pix[i+1] = byte(min((uint32(pix[i+1])*255+a/2)/a, 255))
			pix[i+2] = byte(min((uint32(pix[i+2])*255+a/2)/a, 255))
		}
	}
	return pix
}

func bitmapBaseline(face *font.Face, height int, fallback float32) float32 {
	fext, ok := face.FontHExtents()
	if !ok || !(fext.Ascender > 0 && fext.Descender < 0) {
		return fallback
	}
	total := fext.Ascender - fext.Descender

	return float32(math.Round(float64(height) * float64(fext.Ascender/total)))
}
