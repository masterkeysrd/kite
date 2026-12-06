package text

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
	"sync"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"golang.org/x/image/vector"
)

const (
	colrMaxDepth  = 64
	colrMaxPixels = 4 << 20
)

type colrMatrix struct {
	xx, yx float64
	xy, yy float64
	dx, dy float64
}

func colrIdentity() colrMatrix {
	return colrMatrix{xx: 1, yy: 1}
}

func (m colrMatrix) mul(t colrMatrix) colrMatrix {
	return colrMatrix{
		xx: m.xx*t.xx + m.xy*t.yx,
		yx: m.yx*t.xx + m.yy*t.yx,
		xy: m.xx*t.xy + m.xy*t.yy,
		yy: m.yx*t.xy + m.yy*t.yy,
		dx: m.xx*t.dx + m.xy*t.dy + m.dx,
		dy: m.yx*t.dx + m.yy*t.dy + m.dy,
	}
}

func (m colrMatrix) apply(x, y float64) (float64, float64) {
	return m.xx*x + m.xy*y + m.dx, m.yx*x + m.yy*y + m.dy
}

func (m colrMatrix) invert() (colrMatrix, bool) {
	det := m.xx*m.yy - m.xy*m.yx
	if math.Abs(det) < 1e-12 {
		return colrMatrix{}, false
	}
	invDet := 1.0 / det
	ixx := m.yy * invDet
	iyx := -m.yx * invDet
	ixy := -m.xy * invDet
	iyy := m.xx * invDet
	return colrMatrix{
		xx: ixx,
		yx: iyx,
		xy: ixy,
		yy: iyy,
		dx: -(ixx*m.dx + ixy*m.dy),
		dy: -(iyx*m.dx + iyy*m.dy),
	}, true
}

func colrTranslate(dx, dy float64) colrMatrix {
	return colrMatrix{xx: 1, yy: 1, dx: dx, dy: dy}
}

func colrScale(sx, sy float64) colrMatrix {
	return colrMatrix{xx: sx, yy: sy}
}

func colrScaleAroundCenter(sx, sy, cx, cy float64) colrMatrix {
	return colrMatrix{
		xx: sx,
		yy: sy,
		dx: cx * (1 - sx),
		dy: cy * (1 - sy),
	}
}

func colrRotate(angleTurns float64) colrMatrix {
	rad := angleTurns * math.Pi
	s, c := math.Sincos(rad)
	return colrMatrix{
		xx: c,
		yx: s,
		xy: -s,
		yy: c,
	}
}

func colrRotateAroundCenter(angleTurns, cx, cy float64) colrMatrix {
	return colrTranslate(cx, cy).mul(colrRotate(angleTurns)).mul(colrTranslate(-cx, -cy))
}

func colrSkew(xSkewTurns, ySkewTurns float64) colrMatrix {
	tx := math.Tan(xSkewTurns * math.Pi)
	ty := math.Tan(ySkewTurns * math.Pi)
	return colrMatrix{
		xx: 1,
		yx: ty,
		xy: -tx,
		yy: 1,
	}
}

func colrSkewAroundCenter(xSkewTurns, ySkewTurns, cx, cy float64) colrMatrix {
	return colrTranslate(cx, cy).mul(colrSkew(xSkewTurns, ySkewTurns)).mul(colrTranslate(-cx, -cy))
}

type colrScratch struct {
	raster   vector.Rasterizer
	maskPix  []byte
	mask     image.Alpha
	stops    []colrStop
	outlines map[font.GID]font.GlyphOutline
}

var colrScratchPool = sync.Pool{
	New: func() any {
		return &colrScratch{
			outlines: make(map[font.GID]font.GlyphOutline, 16),
		}
	},
}

type colrRenderer struct {
	face      *font.Face
	colr      *tables.COLR1
	palette   []tables.ColorRecord
	coords    []tables.Coord
	scale     float64
	subpixelX float64
	left      int
	top       int
	width     int
	height    int
	pxToFont  colrMatrix
	scratch   *colrScratch
	raster    *vector.Rasterizer
}

func (r *colrRenderer) outline(gid font.GID) (font.GlyphOutline, bool) {
	if cached, ok := r.scratch.outlines[gid]; ok {
		return cached, len(cached.Segments) > 0
	}
	outline, ok := r.face.GlyphDataOutline(gid)
	if !ok {
		r.scratch.outlines[gid] = font.GlyphOutline{}
		return font.GlyphOutline{}, false
	}
	r.scratch.outlines[gid] = outline
	return outline, len(outline.Segments) > 0
}

func rasterizeCOLRv1Glyph(face *font.Face, gid font.GID, paint tables.PaintTable, ppem, subpixelX float32) (GlyphBitmap, bool) {
	if face == nil || face.COLR == nil || len(face.CPAL) == 0 || paint == nil {
		return GlyphBitmap{}, false
	}
	upem := face.Upem()
	if upem == 0 {
		return GlyphBitmap{}, false
	}
	sc := colrScratchPool.Get().(*colrScratch)
	defer func() {
		clear(sc.outlines)
		sc.stops = sc.stops[:0]
		colrScratchPool.Put(sc)
	}()
	r := colrRenderer{
		face:      face,
		colr:      face.COLR,
		palette:   face.CPAL[0],
		coords:    face.Coords(),
		scale:     float64(ppem) / float64(upem),
		subpixelX: float64(subpixelX),
		scratch:   sc,
		raster:    &sc.raster,
	}
	minX, minY, maxX, maxY, hasClipBox, ok := r.glyphBounds(gid, paint)
	if !ok {
		return GlyphBitmap{}, false
	}
	left := int(math.Floor(minX*r.scale+r.subpixelX)) - 1
	top := int(math.Floor(-maxY*r.scale)) - 1
	width := int(math.Ceil(maxX*r.scale+r.subpixelX)) + 1 - left
	height := int(math.Ceil(-minY*r.scale)) + 1 - top
	if width <= 0 || height <= 0 || int64(width)*int64(height) > colrMaxPixels {
		return GlyphBitmap{}, false
	}
	r.left = left
	r.top = top
	r.width = width
	r.height = height
	invScale := 1.0 / r.scale
	r.pxToFont = colrMatrix{
		xx: invScale,
		yy: -invScale,
		dx: (float64(left) - r.subpixelX) * invScale,
		dy: -float64(top) * invScale,
	}
	r.raster.Reset(width, height)

	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	r.renderPaint(canvas, paint, colrIdentity(), 0)
	if hasClipBox {
		clearGutterRGBA(canvas)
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

func clearGutterRGBA(img *image.RGBA) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w < 2 || h < 2 {
		clear(img.Pix)
		return
	}
	stride := img.Stride
	clear(img.Pix[:w*4])
	clear(img.Pix[(h-1)*stride : (h-1)*stride+w*4])
	for y := 1; y < h-1; y++ {
		row := img.Pix[y*stride:]
		row[0], row[1], row[2], row[3] = 0, 0, 0, 0
		off := (w - 1) * 4
		row[off], row[off+1], row[off+2], row[off+3] = 0, 0, 0, 0
	}
}

func (r *colrRenderer) varDelta(base, offset uint32) float32 {
	if base == 0xFFFFFFFF || r.colr.ItemVariationStore == nil || len(r.coords) == 0 {
		return 0
	}
	idx := base + offset
	var storeIdx tables.VariationStoreIndex
	if m := r.colr.VarIndexMap; m != nil && len(m.Map) > 0 {
		if int(idx) < len(m.Map) {
			storeIdx = m.Map[idx]
		} else {
			storeIdx = m.Map[len(m.Map)-1]
		}
	} else {
		storeIdx = tables.VariationStoreIndex{
			DeltaSetOuter: uint16(idx >> 16),
			DeltaSetInner: uint16(idx),
		}
	}
	return r.colr.ItemVariationStore.GetDelta(storeIdx, r.coords)
}

func (r *colrRenderer) varFWord(v int16, base, offset uint32) float64 {
	return float64(v) + float64(r.varDelta(base, offset))
}

func (r *colrRenderer) varUFWord(v uint16, base, offset uint32) float64 {
	res := float64(v) + float64(r.varDelta(base, offset))
	if res < 0 {
		return 0
	}
	return res
}

func (r *colrRenderer) varF2Dot14(v tables.Fixed214, base, offset uint32) float64 {
	return (float64(v) + float64(r.varDelta(base, offset))) / 16384.0
}

func (r *colrRenderer) varFixed(v tables.Float1616, base, offset uint32) float64 {
	return float64(v) + float64(r.varDelta(base, offset))/65536.0
}

func f2dot14(v tables.Fixed214) float64 {
	return float64(v) / 16384.0
}

func (r *colrRenderer) paletteColor(paletteIndex uint16, alpha float64) (color.NRGBA, bool) {
	aScale := clamp01(alpha)
	if paletteIndex == 0xFFFF {
		return color.NRGBA{R: 0, G: 0, B: 0, A: byte(math.Round(255 * aScale))}, true
	}
	if int(paletteIndex) >= len(r.palette) {
		return color.NRGBA{}, false
	}
	rec := r.palette[paletteIndex]
	return color.NRGBA{
		R: rec.Red,
		G: rec.Green,
		B: rec.Blue,
		A: byte(math.Round(float64(rec.Alpha) * aScale)),
	}, true
}

func (r *colrRenderer) paletteColorPremul(paletteIndex uint16, alpha float64) [4]float64 {
	col, ok := r.paletteColor(paletteIndex, alpha)
	if !ok {
		return [4]float64{}
	}
	a := float64(col.A) / 255.0
	return [4]float64{
		(float64(col.R) / 255.0) * a,
		(float64(col.G) / 255.0) * a,
		(float64(col.B) / 255.0) * a,
		a,
	}
}

func (r *colrRenderer) glyphBounds(gid font.GID, paint tables.PaintTable) (minX, minY, maxX, maxY float64, hasClipBox, ok bool) {
	if cb, found := r.colr.ClipList.Search(tables.GlyphID(gid)); found {
		switch box := cb.(type) {
		case tables.ClipBoxFormat1:
			if box.XMax > box.XMin && box.YMax > box.YMin {
				return float64(box.XMin), float64(box.YMin), float64(box.XMax), float64(box.YMax), true, true
			}
		case tables.ClipBoxFormat2:
			x0 := r.varFWord(box.XMin, box.VarIndexBase, 0)
			y0 := r.varFWord(box.YMin, box.VarIndexBase, 1)
			x1 := r.varFWord(box.XMax, box.VarIndexBase, 2)
			y1 := r.varFWord(box.YMax, box.VarIndexBase, 3)
			if x1 > x0 && y1 > y0 {
				return x0, y0, x1, y1, true, true
			}
		}
	}
	var b boundsAcc
	r.collectPaintBounds(&b, paint, colrIdentity(), 0)
	if !b.has {
		return 0, 0, 0, 0, false, false
	}
	return b.minX, b.minY, b.maxX, b.maxY, false, true
}

type boundsAcc struct {
	has                    bool
	minX, minY, maxX, maxY float64
}

func (b *boundsAcc) add(x, y float64) {
	if !b.has {
		b.minX, b.maxX = x, x
		b.minY, b.maxY = y, y
		b.has = true
		return
	}
	b.minX = min(b.minX, x)
	b.minY = min(b.minY, y)
	b.maxX = max(b.maxX, x)
	b.maxY = max(b.maxY, y)
}

func (b *boundsAcc) addOutline(segments []font.Segment, m colrMatrix) {
	for _, seg := range segments {
		for _, pt := range seg.ArgsSlice() {
			x, y := m.apply(float64(pt.X), float64(pt.Y))
			b.add(x, y)
		}
	}
}

func (r *colrRenderer) extractTransform(paint tables.PaintTable) (child tables.PaintTable, t colrMatrix, isTransform bool) {
	switch p := paint.(type) {
	case tables.PaintTransform:
		return p.Paint, colrMatrix{
			xx: float64(p.Transform.Xx),
			yx: float64(p.Transform.Yx),
			xy: float64(p.Transform.Xy),
			yy: float64(p.Transform.Yy),
			dx: float64(p.Transform.Dx),
			dy: float64(p.Transform.Dy),
		}, true
	case tables.PaintVarTransform:
		return p.Paint, colrMatrix{
			xx: r.varFixed(p.Transform.Xx, p.Transform.VarIndexBase, 0),
			yx: r.varFixed(p.Transform.Yx, p.Transform.VarIndexBase, 1),
			xy: r.varFixed(p.Transform.Xy, p.Transform.VarIndexBase, 2),
			yy: r.varFixed(p.Transform.Yy, p.Transform.VarIndexBase, 3),
			dx: r.varFixed(p.Transform.Dx, p.Transform.VarIndexBase, 4),
			dy: r.varFixed(p.Transform.Dy, p.Transform.VarIndexBase, 5),
		}, true
	case tables.PaintTranslate:
		return p.Paint, colrTranslate(float64(p.Dx), float64(p.Dy)), true
	case tables.PaintVarTranslate:
		return p.Paint, colrTranslate(
			r.varFWord(p.Dx, p.VarIndexBase, 0),
			r.varFWord(p.Dy, p.VarIndexBase, 1),
		), true
	case tables.PaintScale:
		return p.Paint, colrScale(f2dot14(p.ScaleX), f2dot14(p.ScaleY)), true
	case tables.PaintVarScale:
		return p.Paint, colrScale(
			r.varF2Dot14(p.ScaleX, p.VarIndexBase, 0),
			r.varF2Dot14(p.ScaleY, p.VarIndexBase, 1),
		), true
	case tables.PaintScaleAroundCenter:
		return p.Paint, colrScaleAroundCenter(
			f2dot14(p.ScaleX), f2dot14(p.ScaleY),
			float64(p.CenterX), float64(p.CenterY),
		), true
	case tables.PaintVarScaleAroundCenter:
		return p.Paint, colrScaleAroundCenter(
			r.varF2Dot14(p.ScaleX, p.VarIndexBase, 0),
			r.varF2Dot14(p.ScaleY, p.VarIndexBase, 1),
			r.varFWord(p.CenterX, p.VarIndexBase, 2),
			r.varFWord(p.CenterY, p.VarIndexBase, 3),
		), true
	case tables.PaintScaleUniform:
		s := f2dot14(p.Scale)
		return p.Paint, colrScale(s, s), true
	case tables.PaintVarScaleUniform:
		s := r.varF2Dot14(p.Scale, p.VarIndexBase, 0)
		return p.Paint, colrScale(s, s), true
	case tables.PaintScaleUniformAroundCenter:
		s := f2dot14(p.Scale)
		return p.Paint, colrScaleAroundCenter(s, s, float64(p.CenterX), float64(p.CenterY)), true
	case tables.PaintVarScaleUniformAroundCenter:
		s := r.varF2Dot14(p.Scale, p.VarIndexBase, 0)
		return p.Paint, colrScaleAroundCenter(
			s, s,
			r.varFWord(p.CenterX, p.VarIndexBase, 1),
			r.varFWord(p.CenterY, p.VarIndexBase, 2),
		), true
	case tables.PaintRotate:
		return p.Paint, colrRotate(f2dot14(p.Angle)), true
	case tables.PaintVarRotate:
		return p.Paint, colrRotate(r.varF2Dot14(p.Angle, p.VarIndexBase, 0)), true
	case tables.PaintRotateAroundCenter:
		return p.Paint, colrRotateAroundCenter(
			f2dot14(p.Angle),
			float64(p.CenterX), float64(p.CenterY),
		), true
	case tables.PaintVarRotateAroundCenter:
		return p.Paint, colrRotateAroundCenter(
			r.varF2Dot14(p.Angle, p.VarIndexBase, 0),
			r.varFWord(p.CenterX, p.VarIndexBase, 1),
			r.varFWord(p.CenterY, p.VarIndexBase, 2),
		), true
	case tables.PaintSkew:
		return p.Paint, colrSkew(f2dot14(p.XSkewAngle), f2dot14(p.YSkewAngle)), true
	case tables.PaintVarSkew:
		return p.Paint, colrSkew(
			r.varF2Dot14(p.XSkewAngle, p.VarIndexBase, 0),
			r.varF2Dot14(p.YSkewAngle, p.VarIndexBase, 1),
		), true
	case tables.PaintSkewAroundCenter:
		return p.Paint, colrSkewAroundCenter(
			f2dot14(p.XSkewAngle), f2dot14(p.YSkewAngle),
			float64(p.CenterX), float64(p.CenterY),
		), true
	case tables.PaintVarSkewAroundCenter:
		return p.Paint, colrSkewAroundCenter(
			r.varF2Dot14(p.XSkewAngle, p.VarIndexBase, 0),
			r.varF2Dot14(p.YSkewAngle, p.VarIndexBase, 1),
			r.varFWord(p.CenterX, p.VarIndexBase, 2),
			r.varFWord(p.CenterY, p.VarIndexBase, 3),
		), true
	default:
		return nil, colrMatrix{}, false
	}
}

func (r *colrRenderer) collectPaintBounds(b *boundsAcc, paint tables.PaintTable, m colrMatrix, depth int) {
	if paint == nil || depth >= colrMaxDepth {
		return
	}
	if child, t, ok := r.extractTransform(paint); ok {
		r.collectPaintBounds(b, child, m.mul(t), depth+1)
		return
	}
	switch p := paint.(type) {
	case tables.PaintColrLayers:
		layers, err := r.colr.LayerList.Resolve(p)
		if err != nil {
			return
		}
		for _, layer := range layers {
			r.collectPaintBounds(b, layer, m, depth+1)
		}
	case tables.PaintColrLayersResolved:
		for _, layer := range p {
			if outline, ok := r.outline(font.GID(layer.GlyphID)); ok {
				b.addOutline(outline.Segments, m)
			}
		}
	case tables.PaintColrGlyph:
		sub, ok := r.colr.Search(tables.GlyphID(p.GlyphID))
		if !ok {
			return
		}
		r.collectPaintBounds(b, sub, m, depth+1)
	case tables.PaintGlyph:
		if outline, ok := r.outline(font.GID(p.GlyphID)); ok {
			b.addOutline(outline.Segments, m)
		}
	case tables.PaintComposite:
		r.collectPaintBounds(b, p.BackdropPaint, m, depth+1)
		r.collectPaintBounds(b, p.SourcePaint, m, depth+1)
	}
}

func (r *colrRenderer) renderPaint(dst *image.RGBA, paint tables.PaintTable, m colrMatrix, depth int) {
	if paint == nil || depth >= colrMaxDepth {
		return
	}
	if child, t, ok := r.extractTransform(paint); ok {
		r.renderPaint(dst, child, m.mul(t), depth+1)
		return
	}
	switch p := paint.(type) {
	case tables.PaintColrLayers:
		layers, err := r.colr.LayerList.Resolve(p)
		if err != nil {
			return
		}
		for _, layer := range layers {
			r.renderPaint(dst, layer, m, depth+1)
		}
	case tables.PaintColrLayersResolved:
		for _, layer := range p {
			outline, ok := r.outline(font.GID(layer.GlyphID))
			if !ok {
				continue
			}
			col, ok := r.paletteColor(layer.PaletteIndex, 1)
			if !ok || col.A == 0 {
				continue
			}
			r.raster.Reset(r.width, r.height)
			r.traceOutline(outline.Segments, m)
			r.raster.Draw(dst, dst.Bounds(), image.NewUniform(col), image.Point{})
		}
	case tables.PaintColrGlyph:
		sub, ok := r.colr.Search(tables.GlyphID(p.GlyphID))
		if !ok {
			return
		}
		r.renderPaint(dst, sub, m, depth+1)
	case tables.PaintGlyph:
		r.renderPaintGlyph(dst, p, m, depth+1)
	case tables.PaintComposite:
		r.renderComposite(dst, p, m, depth+1)
	case tables.PaintSolid, tables.PaintVarSolid,
		tables.PaintLinearGradient, tables.PaintVarLinearGradient,
		tables.PaintRadialGradient, tables.PaintVarRadialGradient,
		tables.PaintSweepGradient, tables.PaintVarSweepGradient:
		r.fillRectPaint(dst, paint, m, nil)
	}
}

func (r *colrRenderer) renderPaintGlyph(dst *image.RGBA, p tables.PaintGlyph, m colrMatrix, depth int) {
	if depth >= colrMaxDepth || p.Paint == nil {
		return
	}
	outline, ok := r.outline(font.GID(p.GlyphID))
	if !ok {
		return
	}

	// Unwrap any pure transforms on p.Paint for solid/gradient fast paths.
	inner := p.Paint
	innerM := m
	innerDepth := depth
	for innerDepth < colrMaxDepth {
		child, t, ok := r.extractTransform(inner)
		if !ok {
			break
		}
		inner = child
		innerM = innerM.mul(t)
		innerDepth++
	}
	if innerDepth >= colrMaxDepth || inner == nil {
		return
	}

	switch sp := inner.(type) {
	case tables.PaintSolid:
		col, ok := r.paletteColor(sp.PaletteIndex, f2dot14(sp.Alpha))
		if !ok || col.A == 0 {
			return
		}
		r.raster.Reset(r.width, r.height)
		r.traceOutline(outline.Segments, m)
		r.raster.Draw(dst, dst.Bounds(), image.NewUniform(col), image.Point{})
		return
	case tables.PaintVarSolid:
		col, ok := r.paletteColor(sp.PaletteIndex, r.varF2Dot14(sp.Alpha, sp.VarIndexBase, 0))
		if !ok || col.A == 0 {
			return
		}
		r.raster.Reset(r.width, r.height)
		r.traceOutline(outline.Segments, m)
		r.raster.Draw(dst, dst.Bounds(), image.NewUniform(col), image.Point{})
		return
	case tables.PaintLinearGradient, tables.PaintVarLinearGradient,
		tables.PaintRadialGradient, tables.PaintVarRadialGradient,
		tables.PaintSweepGradient, tables.PaintVarSweepGradient:
		mask := r.rasterizeMask(outline.Segments, m)
		r.fillRectPaint(dst, inner, innerM, mask)
		return
	}

	r.raster.Reset(r.width, r.height)
	r.traceOutline(outline.Segments, m)
	mask := image.NewAlpha(image.Rect(0, 0, r.width, r.height))
	r.raster.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	scratch := image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	r.renderPaint(scratch, p.Paint, m, depth)
	compositeMaskedSrcOver(dst, scratch, mask)
}

func (r *colrRenderer) rasterizeMask(segments []font.Segment, m colrMatrix) *image.Alpha {
	r.raster.Reset(r.width, r.height)
	r.traceOutline(segments, m)
	need := r.width * r.height
	if cap(r.scratch.maskPix) < need {
		r.scratch.maskPix = make([]byte, need)
	}
	pix := r.scratch.maskPix[:need]
	clear(pix)
	r.scratch.mask = image.Alpha{
		Pix:    pix,
		Stride: r.width,
		Rect:   image.Rect(0, 0, r.width, r.height),
	}
	r.raster.Draw(&r.scratch.mask, r.scratch.mask.Rect, image.Opaque, image.Point{})
	return &r.scratch.mask
}

func (r *colrRenderer) traceOutline(segments []font.Segment, m colrMatrix) {
	scale := r.scale
	subpixelX := r.subpixelX
	left := float64(r.left)
	top := float64(r.top)
	pixel := func(pt font.SegmentPoint) (float32, float32) {
		mx, my := m.apply(float64(pt.X), float64(pt.Y))
		return float32(mx*scale + subpixelX - left), float32(-my*scale - top)
	}
	for _, seg := range segments {
		x, y := pixel(seg.Args[0])
		switch seg.Op {
		case ot.SegmentOpMoveTo:
			r.raster.ClosePath()
			r.raster.MoveTo(x, y)
		case ot.SegmentOpLineTo:
			r.raster.LineTo(x, y)
		case ot.SegmentOpQuadTo:
			x1, y1 := pixel(seg.Args[1])
			r.raster.QuadTo(x, y, x1, y1)
		case ot.SegmentOpCubeTo:
			x1, y1 := pixel(seg.Args[1])
			x2, y2 := pixel(seg.Args[2])
			r.raster.CubeTo(x, y, x1, y1, x2, y2)
		}
	}
	r.raster.ClosePath()
}

func (r *colrRenderer) renderComposite(dst *image.RGBA, p tables.PaintComposite, m colrMatrix, depth int) {
	if depth >= colrMaxDepth {
		return
	}
	backdrop := image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	source := image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	r.renderPaint(backdrop, p.BackdropPaint, m, depth)
	r.renderPaint(source, p.SourcePaint, m, depth)
	compositeBuffers(backdrop, source, p.CompositeMode)
	compositeBuffers(dst, backdrop, tables.CompositeSrcOver)
}

type colrStop struct {
	offset float64
	color  [4]float64 // premultiplied RGBA in [0..1]
}

type colrColorLine struct {
	extend tables.Extend
	stops  []colrStop
	minOff float64
	maxOff float64
	span   float64
}

func (r *colrRenderer) buildColorLine(cl tables.ColorLine) colrColorLine {
	n := len(cl.ColorStops)
	stops := slices.Grow(r.scratch.stops[:0], n)[:n]
	r.scratch.stops = stops
	for i, s := range cl.ColorStops {
		stops[i] = colrStop{
			offset: f2dot14(s.StopOffset),
			color:  r.paletteColorPremul(s.PaletteIndex, f2dot14(s.Alpha)),
		}
	}
	return finalizeColorLine(cl.Extend, stops)
}

func (r *colrRenderer) buildVarColorLine(cl tables.VarColorLine) colrColorLine {
	n := len(cl.ColorStops)
	stops := slices.Grow(r.scratch.stops[:0], n)[:n]
	r.scratch.stops = stops
	for i, s := range cl.ColorStops {
		stops[i] = colrStop{
			offset: r.varF2Dot14(s.StopOffset, s.VarIndexBase, 0),
			color:  r.paletteColorPremul(s.PaletteIndex, r.varF2Dot14(s.Alpha, s.VarIndexBase, 1)),
		}
	}
	return finalizeColorLine(cl.Extend, stops)
}

func finalizeColorLine(extend tables.Extend, stops []colrStop) colrColorLine {
	if len(stops) == 0 {
		return colrColorLine{extend: extend}
	}
	slices.SortStableFunc(stops, func(a, b colrStop) int {
		return cmp.Compare(a.offset, b.offset)
	})
	minOff := stops[0].offset
	maxOff := stops[len(stops)-1].offset
	return colrColorLine{
		extend: extend,
		stops:  stops,
		minOff: minOff,
		maxOff: maxOff,
		span:   maxOff - minOff,
	}
}

func (cl *colrColorLine) eval(t float64) [4]float64 {
	n := len(cl.stops)
	if n == 0 {
		return [4]float64{}
	}
	if n == 1 || cl.span <= 0 {
		if t <= cl.minOff {
			return cl.stops[0].color
		}
		return cl.stops[n-1].color
	}
	switch cl.extend {
	case tables.ExtendPad:
		if t <= cl.minOff {
			return cl.stops[0].color
		}
		if t >= cl.maxOff {
			return cl.stops[n-1].color
		}
	case tables.ExtendRepeat:
		u := (t - cl.minOff) / cl.span
		t = cl.minOff + (u-math.Floor(u))*cl.span
	case tables.ExtendReflect:
		u := (t - cl.minOff) / cl.span
		p := math.Floor(u)
		frac := u - p
		if int64(p)&1 != 0 {
			frac = 1 - frac
		}
		t = cl.minOff + frac*cl.span
	default:
		if t <= cl.minOff {
			return cl.stops[0].color
		}
		if t >= cl.maxOff {
			return cl.stops[n-1].color
		}
	}

	if t <= cl.stops[0].offset {
		return cl.stops[0].color
	}
	for i := 1; i < n; i++ {
		if t <= cl.stops[i].offset {
			s0 := cl.stops[i-1]
			s1 := cl.stops[i]
			d := s1.offset - s0.offset
			if d <= 0 {
				return s1.color
			}
			f := (t - s0.offset) / d
			return [4]float64{
				s0.color[0] + (s1.color[0]-s0.color[0])*f,
				s0.color[1] + (s1.color[1]-s0.color[1])*f,
				s0.color[2] + (s1.color[2]-s0.color[2])*f,
				s0.color[3] + (s1.color[3]-s0.color[3])*f,
			}
		}
	}
	return cl.stops[n-1].color
}

func (r *colrRenderer) fillRectPaint(dst *image.RGBA, paint tables.PaintTable, m colrMatrix, mask *image.Alpha) {
	invM, ok := m.invert()
	if !ok {
		return
	}
	pxToLocal := invM.mul(r.pxToFont)

	switch p := paint.(type) {
	case tables.PaintSolid:
		c := r.paletteColorPremul(p.PaletteIndex, f2dot14(p.Alpha))
		fillConstant(dst, c, mask)
	case tables.PaintVarSolid:
		c := r.paletteColorPremul(p.PaletteIndex, r.varF2Dot14(p.Alpha, p.VarIndexBase, 0))
		fillConstant(dst, c, mask)
	case tables.PaintLinearGradient:
		cl := r.buildColorLine(p.ColorLine)
		r.fillLinearGradient(dst, pxToLocal, cl,
			float64(p.X0), float64(p.Y0),
			float64(p.X1), float64(p.Y1),
			float64(p.X2), float64(p.Y2), mask)
	case tables.PaintVarLinearGradient:
		cl := r.buildVarColorLine(p.ColorLine)
		r.fillLinearGradient(dst, pxToLocal, cl,
			r.varFWord(p.X0, p.VarIndexBase, 0), r.varFWord(p.Y0, p.VarIndexBase, 1),
			r.varFWord(p.X1, p.VarIndexBase, 2), r.varFWord(p.Y1, p.VarIndexBase, 3),
			r.varFWord(p.X2, p.VarIndexBase, 4), r.varFWord(p.Y2, p.VarIndexBase, 5), mask)
	case tables.PaintRadialGradient:
		cl := r.buildColorLine(p.ColorLine)
		r.fillRadialGradient(dst, pxToLocal, cl,
			float64(p.X0), float64(p.Y0), float64(p.Radius0),
			float64(p.X1), float64(p.Y1), float64(p.Radius1), mask)
	case tables.PaintVarRadialGradient:
		cl := r.buildVarColorLine(p.ColorLine)
		r.fillRadialGradient(dst, pxToLocal, cl,
			r.varFWord(p.X0, p.VarIndexBase, 0), r.varFWord(p.Y0, p.VarIndexBase, 1), r.varUFWord(p.Radius0, p.VarIndexBase, 2),
			r.varFWord(p.X1, p.VarIndexBase, 3), r.varFWord(p.Y1, p.VarIndexBase, 4), r.varUFWord(p.Radius1, p.VarIndexBase, 5), mask)
	case tables.PaintSweepGradient:
		cl := r.buildColorLine(p.ColorLine)
		r.fillSweepGradient(dst, pxToLocal, cl,
			float64(p.CenterX), float64(p.CenterY),
			f2dot14(p.StartAngle), f2dot14(p.EndAngle), mask)
	case tables.PaintVarSweepGradient:
		cl := r.buildVarColorLine(p.ColorLine)
		r.fillSweepGradient(dst, pxToLocal, cl,
			r.varFWord(p.CenterX, p.VarIndexBase, 0), r.varFWord(p.CenterY, p.VarIndexBase, 1),
			r.varF2Dot14(p.StartAngle, p.VarIndexBase, 2), r.varF2Dot14(p.EndAngle, p.VarIndexBase, 3), mask)
	}
}

func fillConstant(dst *image.RGBA, src [4]float64, mask *image.Alpha) {
	if src[3] <= 0 {
		return
	}
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for py := 0; py < h; py++ {
		dstRow := dst.Pix[py*dst.Stride:]
		var maskRow []byte
		if mask != nil {
			maskRow = mask.Pix[py*mask.Stride:]
		}
		for px := 0; px < w; px++ {
			mAlpha := 1.0
			if maskRow != nil {
				ma := maskRow[px]
				if ma == 0 {
					continue
				}
				mAlpha = float64(ma) / 255.0
			}
			blendSrcOverFloat(dstRow[px*4:], src, mAlpha)
		}
	}
}

func (r *colrRenderer) fillLinearGradient(dst *image.RGBA, pxToLocal colrMatrix, cl colrColorLine, x0, y0, x1, y1, x2, y2 float64, mask *image.Alpha) {
	if len(cl.stops) == 0 {
		return
	}
	nx := -(y2 - y0)
	ny := x2 - x0
	denom := (x1-x0)*nx + (y1-y0)*ny
	if math.Abs(denom) < 1e-9 {
		return
	}
	gx := nx / denom
	gy := ny / denom
	gc := -(x0*gx + y0*gy)

	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for py := 0; py < h; py++ {
		dstRow := dst.Pix[py*dst.Stride:]
		var maskRow []byte
		if mask != nil {
			maskRow = mask.Pix[py*mask.Stride:]
		}
		fy := float64(py) + 0.5
		for px := 0; px < w; px++ {
			mAlpha := 1.0
			if maskRow != nil {
				ma := maskRow[px]
				if ma == 0 {
					continue
				}
				mAlpha = float64(ma) / 255.0
			}
			lx, ly := pxToLocal.apply(float64(px)+0.5, fy)
			t := lx*gx + ly*gy + gc
			c := cl.eval(t)
			blendSrcOverFloat(dstRow[px*4:], c, mAlpha)
		}
	}
}

func (r *colrRenderer) fillRadialGradient(dst *image.RGBA, pxToLocal colrMatrix, cl colrColorLine, x0, y0, r0, x1, y1, r1 float64, mask *image.Alpha) {
	if len(cl.stops) == 0 {
		return
	}
	dx := x1 - x0
	dy := y1 - y0
	dr := r1 - r0
	if dx == 0 && dy == 0 && dr == 0 {
		return
	}
	a := dx*dx + dy*dy - dr*dr

	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for py := 0; py < h; py++ {
		dstRow := dst.Pix[py*dst.Stride:]
		var maskRow []byte
		if mask != nil {
			maskRow = mask.Pix[py*mask.Stride:]
		}
		fy := float64(py) + 0.5
		for px := 0; px < w; px++ {
			mAlpha := 1.0
			if maskRow != nil {
				ma := maskRow[px]
				if ma == 0 {
					continue
				}
				mAlpha = float64(ma) / 255.0
			}
			lx, ly := pxToLocal.apply(float64(px)+0.5, fy)
			qx := lx - x0
			qy := ly - y0
			b := qx*dx + qy*dy + r0*dr
			c := qx*qx + qy*qy - r0*r0

			var t float64
			var valid bool
			if math.Abs(a) < 1e-9 {
				if math.Abs(b) >= 1e-9 {
					t = c / (2 * b)
					if r0+t*dr >= -1e-6 {
						valid = true
					}
				}
			} else {
				disc := b*b - a*c
				if disc >= 0 {
					sqrtD := math.Sqrt(disc)
					t1 := (b + sqrtD) / a
					t2 := (b - sqrtD) / a
					if t1 < t2 {
						t1, t2 = t2, t1
					}
					if r0+t1*dr >= -1e-6 {
						t = t1
						valid = true
					} else if r0+t2*dr >= -1e-6 {
						t = t2
						valid = true
					}
				}
			}
			if !valid {
				continue
			}
			col := cl.eval(t)
			blendSrcOverFloat(dstRow[px*4:], col, mAlpha)
		}
	}
}

func (r *colrRenderer) fillSweepGradient(dst *image.RGBA, pxToLocal colrMatrix, cl colrColorLine, cx, cy, startAngle, endAngle float64, mask *image.Alpha) {
	if len(cl.stops) == 0 || startAngle == endAngle {
		return
	}
	// Convert Fixed214 angles to turns [0..1) per COLRv1 spec: (angle + 1.0) * 180 / 360.
	a0 := (startAngle + 1.0) * 0.5
	a1 := (endAngle + 1.0) * 0.5
	reversed := false
	if a0 > a1 {
		a0, a1 = a1, a0
		reversed = true
	}
	spanTurns := a1 - a0
	if spanTurns < 1e-9 {
		return
	}
	a0Mod := a0 - math.Floor(a0)

	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for py := 0; py < h; py++ {
		dstRow := dst.Pix[py*dst.Stride:]
		var maskRow []byte
		if mask != nil {
			maskRow = mask.Pix[py*mask.Stride:]
		}
		fy := float64(py) + 0.5
		for px := 0; px < w; px++ {
			mAlpha := 1.0
			if maskRow != nil {
				ma := maskRow[px]
				if ma == 0 {
					continue
				}
				mAlpha = float64(ma) / 255.0
			}
			lx, ly := pxToLocal.apply(float64(px)+0.5, fy)
			ang := math.Atan2(ly-cy, lx-cx)
			if ang < 0 {
				ang += 2 * math.Pi
			}
			angTurn := ang / (2 * math.Pi)
			delta := angTurn - a0Mod
			if delta < 0 {
				delta += 1.0
			}
			var t float64
			if spanTurns >= 1.0 || delta <= spanTurns {
				t = delta / spanTurns
			} else if cl.extend == tables.ExtendPad {
				gapMid := spanTurns + 0.5*(1.0-spanTurns)
				if delta < gapMid {
					t = 1.0
				} else {
					t = 0.0
				}
			} else {
				t = delta / spanTurns
			}
			if reversed {
				t = 1.0 - t
			}
			col := cl.eval(t)
			blendSrcOverFloat(dstRow[px*4:], col, mAlpha)
		}
	}
}

func blendSrcOverFloat(dst []byte, src [4]float64, mAlpha float64) {
	sa := src[3] * mAlpha
	if sa <= 0 {
		return
	}
	sr := src[0] * mAlpha
	sg := src[1] * mAlpha
	sb := src[2] * mAlpha

	invSa := 1.0 - sa
	dr := float64(dst[0]) / 255.0
	dg := float64(dst[1]) / 255.0
	db := float64(dst[2]) / 255.0
	da := float64(dst[3]) / 255.0

	dst[0] = floatToByte(sr + dr*invSa)
	dst[1] = floatToByte(sg + dg*invSa)
	dst[2] = floatToByte(sb + db*invSa)
	dst[3] = floatToByte(sa + da*invSa)
}

func compositeMaskedSrcOver(dst, src *image.RGBA, mask *image.Alpha) {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for py := 0; py < h; py++ {
		dstRow := dst.Pix[py*dst.Stride:]
		srcRow := src.Pix[py*src.Stride:]
		maskRow := mask.Pix[py*mask.Stride:]
		for px := 0; px < w; px++ {
			ma := maskRow[px]
			if ma == 0 {
				continue
			}
			off := px * 4
			sa := srcRow[off+3]
			if sa == 0 {
				continue
			}
			mAlpha := float64(ma) / 255.0
			blendSrcOverFloat(dstRow[off:], [4]float64{
				float64(srcRow[off]) / 255.0,
				float64(srcRow[off+1]) / 255.0,
				float64(srcRow[off+2]) / 255.0,
				float64(sa) / 255.0,
			}, mAlpha)
		}
	}
}

func compositeBuffers(dst, src *image.RGBA, mode tables.CompositeMode) {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for py := 0; py < h; py++ {
		dstRow := dst.Pix[py*dst.Stride:]
		srcRow := src.Pix[py*src.Stride:]
		for px := 0; px < w; px++ {
			off := px * 4
			sr := float64(srcRow[off]) / 255.0
			sg := float64(srcRow[off+1]) / 255.0
			sb := float64(srcRow[off+2]) / 255.0
			sa := float64(srcRow[off+3]) / 255.0

			br := float64(dstRow[off]) / 255.0
			bg := float64(dstRow[off+1]) / 255.0
			bb := float64(dstRow[off+2]) / 255.0
			ba := float64(dstRow[off+3]) / 255.0

			rr, rg, rb, ra := compositePixel(sr, sg, sb, sa, br, bg, bb, ba, mode)
			dstRow[off] = floatToByte(rr)
			dstRow[off+1] = floatToByte(rg)
			dstRow[off+2] = floatToByte(rb)
			dstRow[off+3] = floatToByte(ra)
		}
	}
}

func compositePixel(sr, sg, sb, sa, br, bg, bb, ba float64, mode tables.CompositeMode) (float64, float64, float64, float64) {
	switch mode {
	case tables.CompositeClear:
		return 0, 0, 0, 0
	case tables.CompositeSrc:
		return sr, sg, sb, sa
	case tables.CompositeDest:
		return br, bg, bb, ba
	case tables.CompositeSrcOver:
		inv := 1 - sa
		return sr + br*inv, sg + bg*inv, sb + bb*inv, sa + ba*inv
	case tables.CompositeDestOver:
		inv := 1 - ba
		return br + sr*inv, bg + sg*inv, bb + sb*inv, ba + sa*inv
	case tables.CompositeSrcIn:
		return sr * ba, sg * ba, sb * ba, sa * ba
	case tables.CompositeDestIn:
		return br * sa, bg * sa, bb * sa, ba * sa
	case tables.CompositeSrcOut:
		inv := 1 - ba
		return sr * inv, sg * inv, sb * inv, sa * inv
	case tables.CompositeDestOut:
		inv := 1 - sa
		return br * inv, bg * inv, bb * inv, ba * inv
	case tables.CompositeSrcAtop:
		inv := 1 - sa
		return sr*ba + br*inv, sg*ba + bg*inv, sb*ba + bb*inv, ba
	case tables.CompositeDestAtop:
		inv := 1 - ba
		return br*sa + sr*inv, bg*sa + sg*inv, bb*sa + sb*inv, sa
	case tables.CompositeXor:
		invB := 1 - ba
		invS := 1 - sa
		return sr*invB + br*invS, sg*invB + bg*invS, sb*invB + bb*invS, sa + ba - 2*sa*ba
	case tables.CompositePlus:
		return min(1, sr+br), min(1, sg+bg), min(1, sb+bb), min(1, sa+ba)
	}

	if sa == 0 {
		return br, bg, bb, ba
	}
	if ba == 0 {
		return sr, sg, sb, sa
	}
	csR, csG, csB := sr/sa, sg/sa, sb/sa
	cbR, cbG, cbB := br/ba, bg/ba, bb/ba

	var blR, blG, blB float64
	switch mode {
	case tables.CompositeHslHue:
		blR, blG, blB = blendHslHue(cbR, cbG, cbB, csR, csG, csB)
	case tables.CompositeHslSaturation:
		blR, blG, blB = blendHslSaturation(cbR, cbG, cbB, csR, csG, csB)
	case tables.CompositeHslColor:
		blR, blG, blB = blendHslColor(cbR, cbG, cbB, csR, csG, csB)
	case tables.CompositeHslLuminosity:
		blR, blG, blB = blendHslLuminosity(cbR, cbG, cbB, csR, csG, csB)
	default:
		blR = blendSeparable(cbR, csR, mode)
		blG = blendSeparable(cbG, csG, mode)
		blB = blendSeparable(cbB, csB, mode)
	}

	invB := 1 - ba
	invS := 1 - sa
	sab := sa * ba
	rr := sr*invB + br*invS + sab*blR
	rg := sg*invB + bg*invS + sab*blG
	rb := sb*invB + bb*invS + sab*blB
	ra := sa + ba - sab
	return rr, rg, rb, ra
}

func blendSeparable(cb, cs float64, mode tables.CompositeMode) float64 {
	switch mode {
	case tables.CompositeMultiply:
		return cb * cs
	case tables.CompositeScreen:
		return cb + cs - cb*cs
	case tables.CompositeOverlay:
		return blendHardLight(cs, cb)
	case tables.CompositeDarken:
		return min(cb, cs)
	case tables.CompositeLighten:
		return max(cb, cs)
	case tables.CompositeColorDodge:
		if cb <= 0 {
			return 0
		}
		if cs >= 1 {
			return 1
		}
		return min(1, cb/(1-cs))
	case tables.CompositeColorBurn:
		if cb >= 1 {
			return 1
		}
		if cs <= 0 {
			return 0
		}
		return 1 - min(1, (1-cb)/cs)
	case tables.CompositeHardLight:
		return blendHardLight(cb, cs)
	case tables.CompositeSoftLight:
		if cs <= 0.5 {
			return cb - (1-2*cs)*cb*(1-cb)
		}
		var d float64
		if cb <= 0.25 {
			d = ((16*cb-12)*cb + 4) * cb
		} else {
			d = math.Sqrt(cb)
		}
		return cb + (2*cs-1)*(d-cb)
	case tables.CompositeDifference:
		return math.Abs(cb - cs)
	case tables.CompositeExclusion:
		return cb + cs - 2*cb*cs
	default:
		return cs
	}
}

func blendHardLight(cb, cs float64) float64 {
	if cs <= 0.5 {
		return cb * (2 * cs)
	}
	s2 := 2*cs - 1
	return cb + s2 - cb*s2
}

func hslLum(r, g, b float64) float64 {
	return 0.3*r + 0.59*g + 0.11*b
}

func hslSat(r, g, b float64) float64 {
	return max(r, max(g, b)) - min(r, min(g, b))
}

func hslClipColor(r, g, b float64) (float64, float64, float64) {
	l := hslLum(r, g, b)
	n := min(r, min(g, b))
	x := max(r, max(g, b))
	if n < 0 {
		d := l - n
		if d > 0 {
			r = l + (r-l)*l/d
			g = l + (g-l)*l/d
			b = l + (b-l)*l/d
		}
	}
	if x > 1 {
		d := x - l
		if d > 0 {
			r = l + (r-l)*(1-l)/d
			g = l + (g-l)*(1-l)/d
			b = l + (b-l)*(1-l)/d
		}
	}
	return r, g, b
}

func hslSetLum(r, g, b, l float64) (float64, float64, float64) {
	d := l - hslLum(r, g, b)
	return hslClipColor(r+d, g+d, b+d)
}

func hslSetSat(r, g, b, s float64) (float64, float64, float64) {
	c := [3]float64{r, g, b}
	iMin, iMid, iMax := 0, 1, 2
	if c[iMin] > c[iMid] {
		iMin, iMid = iMid, iMin
	}
	if c[iMid] > c[iMax] {
		iMid, iMax = iMax, iMid
	}
	if c[iMin] > c[iMid] {
		iMin, iMid = iMid, iMin
	}
	if c[iMax] > c[iMin] {
		c[iMid] = (c[iMid] - c[iMin]) * s / (c[iMax] - c[iMin])
		c[iMax] = s
	} else {
		c[iMid] = 0
		c[iMax] = 0
	}
	c[iMin] = 0
	return c[0], c[1], c[2]
}

func blendHslHue(cbR, cbG, cbB, csR, csG, csB float64) (float64, float64, float64) {
	r, g, b := hslSetSat(csR, csG, csB, hslSat(cbR, cbG, cbB))
	return hslSetLum(r, g, b, hslLum(cbR, cbG, cbB))
}

func blendHslSaturation(cbR, cbG, cbB, csR, csG, csB float64) (float64, float64, float64) {
	r, g, b := hslSetSat(cbR, cbG, cbB, hslSat(csR, csG, csB))
	return hslSetLum(r, g, b, hslLum(cbR, cbG, cbB))
}

func blendHslColor(cbR, cbG, cbB, csR, csG, csB float64) (float64, float64, float64) {
	return hslSetLum(csR, csG, csB, hslLum(cbR, cbG, cbB))
}

func blendHslLuminosity(cbR, cbG, cbB, csR, csG, csB float64) (float64, float64, float64) {
	return hslSetLum(cbR, cbG, cbB, hslLum(csR, csG, csB))
}

func clamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func floatToByte(v float64) byte {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return byte(math.Round(v * 255.0))
}
