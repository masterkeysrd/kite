package text

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"math"
	"sort"
	"testing"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"golang.org/x/image/font/gofont/goregular"
)

type colr1Builder struct {
	layers     [][]byte
	baseGlyphs []colr1BaseEntry
	clips      []colr1ClipEntry
}

type colr1BaseEntry struct {
	gid   uint16
	paint []byte
}

type colr1ClipEntry struct {
	startGID, endGID uint16
	xMin, yMin       int16
	xMax, yMax       int16
}

func (b *colr1Builder) addLayer(paint []byte) uint32 {
	idx := uint32(len(b.layers))
	b.layers = append(b.layers, paint)
	return idx
}

func (b *colr1Builder) addBaseGlyph(gid uint16, paint []byte) {
	b.baseGlyphs = append(b.baseGlyphs, colr1BaseEntry{gid: gid, paint: paint})
}

func (b *colr1Builder) addClipBox(startGID, endGID uint16, xMin, yMin, xMax, yMax int16) {
	b.clips = append(b.clips, colr1ClipEntry{
		startGID: startGID,
		endGID:   endGID,
		xMin:     xMin,
		yMin:     yMin,
		xMax:     xMax,
		yMax:     yMax,
	})
}

func putOffset24(dst []byte, v uint32) {
	dst[0] = byte(v >> 16)
	dst[1] = byte(v >> 8)
	dst[2] = byte(v)
}

func toF2Dot14(v float64) int16 {
	return int16(math.Round(v * 16384.0))
}

func toFixed1616(v float64) int32 {
	return int32(math.Round(v * 65536.0))
}

type testStop struct {
	offset       float64
	paletteIndex uint16
	alpha        float64
}

func encodeColorLine(extend tables.Extend, stops []testStop) []byte {
	be := binary.BigEndian
	out := make([]byte, 3+len(stops)*6)
	out[0] = byte(extend)
	be.PutUint16(out[1:3], uint16(len(stops)))
	for i, s := range stops {
		off := 3 + i*6
		be.PutUint16(out[off:off+2], uint16(toF2Dot14(s.offset)))
		be.PutUint16(out[off+2:off+4], s.paletteIndex)
		be.PutUint16(out[off+4:off+6], uint16(toF2Dot14(s.alpha)))
	}
	return out
}

func encodePaintColrLayers(numLayers uint8, firstLayerIdx uint32) []byte {
	out := make([]byte, 6)
	out[0] = 1
	out[1] = numLayers
	binary.BigEndian.PutUint32(out[2:6], firstLayerIdx)
	return out
}

func encodePaintSolid(paletteIndex uint16, alpha float64) []byte {
	out := make([]byte, 5)
	out[0] = 2
	binary.BigEndian.PutUint16(out[1:3], paletteIndex)
	binary.BigEndian.PutUint16(out[3:5], uint16(toF2Dot14(alpha)))
	return out
}

func encodePaintLinearGradient(cl []byte, x0, y0, x1, y1, x2, y2 int16) []byte {
	be := binary.BigEndian
	const hdr = 16
	out := make([]byte, hdr+len(cl))
	out[0] = 4
	putOffset24(out[1:4], hdr)
	be.PutUint16(out[4:6], uint16(x0))
	be.PutUint16(out[6:8], uint16(y0))
	be.PutUint16(out[8:10], uint16(x1))
	be.PutUint16(out[10:12], uint16(y1))
	be.PutUint16(out[12:14], uint16(x2))
	be.PutUint16(out[14:16], uint16(y2))
	copy(out[hdr:], cl)
	return out
}

func encodePaintRadialGradient(cl []byte, x0, y0 int16, r0 uint16, x1, y1 int16, r1 uint16) []byte {
	be := binary.BigEndian
	const hdr = 16
	out := make([]byte, hdr+len(cl))
	out[0] = 6
	putOffset24(out[1:4], hdr)
	be.PutUint16(out[4:6], uint16(x0))
	be.PutUint16(out[6:8], uint16(y0))
	be.PutUint16(out[8:10], r0)
	be.PutUint16(out[10:12], uint16(x1))
	be.PutUint16(out[12:14], uint16(y1))
	be.PutUint16(out[14:16], r1)
	copy(out[hdr:], cl)
	return out
}

func encodePaintSweepGradient(cl []byte, cx, cy int16, startAngle, endAngle float64) []byte {
	be := binary.BigEndian
	const hdr = 12
	out := make([]byte, hdr+len(cl))
	out[0] = 8
	putOffset24(out[1:4], hdr)
	be.PutUint16(out[4:6], uint16(cx))
	be.PutUint16(out[6:8], uint16(cy))
	be.PutUint16(out[8:10], uint16(toF2Dot14(startAngle)))
	be.PutUint16(out[10:12], uint16(toF2Dot14(endAngle)))
	copy(out[hdr:], cl)
	return out
}

func encodePaintGlyph(gid uint16, paint []byte) []byte {
	const hdr = 6
	out := make([]byte, hdr+len(paint))
	out[0] = 10
	putOffset24(out[1:4], hdr)
	binary.BigEndian.PutUint16(out[4:6], gid)
	copy(out[hdr:], paint)
	return out
}

func encodePaintColrGlyph(gid uint16) []byte {
	out := make([]byte, 3)
	out[0] = 11
	binary.BigEndian.PutUint16(out[1:3], gid)
	return out
}

func encodePaintTransform(xx, yx, xy, yy, dx, dy float64, paint []byte) []byte {
	be := binary.BigEndian
	const hdr = 7
	const affineLen = 24
	out := make([]byte, hdr+affineLen+len(paint))
	out[0] = 12
	putOffset24(out[1:4], hdr+affineLen)
	putOffset24(out[4:7], hdr)
	be.PutUint32(out[hdr+0:hdr+4], uint32(toFixed1616(xx)))
	be.PutUint32(out[hdr+4:hdr+8], uint32(toFixed1616(yx)))
	be.PutUint32(out[hdr+8:hdr+12], uint32(toFixed1616(xy)))
	be.PutUint32(out[hdr+12:hdr+16], uint32(toFixed1616(yy)))
	be.PutUint32(out[hdr+16:hdr+20], uint32(toFixed1616(dx)))
	be.PutUint32(out[hdr+20:hdr+24], uint32(toFixed1616(dy)))
	copy(out[hdr+affineLen:], paint)
	return out
}

func encodePaintTranslate(dx, dy int16, paint []byte) []byte {
	const hdr = 8
	out := make([]byte, hdr+len(paint))
	out[0] = 14
	putOffset24(out[1:4], hdr)
	binary.BigEndian.PutUint16(out[4:6], uint16(dx))
	binary.BigEndian.PutUint16(out[6:8], uint16(dy))
	copy(out[hdr:], paint)
	return out
}

func encodePaintScaleAroundCenter(sx, sy float64, cx, cy int16, paint []byte) []byte {
	be := binary.BigEndian
	const hdr = 12
	out := make([]byte, hdr+len(paint))
	out[0] = 18
	putOffset24(out[1:4], hdr)
	be.PutUint16(out[4:6], uint16(toF2Dot14(sx)))
	be.PutUint16(out[6:8], uint16(toF2Dot14(sy)))
	be.PutUint16(out[8:10], uint16(cx))
	be.PutUint16(out[10:12], uint16(cy))
	copy(out[hdr:], paint)
	return out
}

func encodePaintRotateAroundCenter(angle float64, cx, cy int16, paint []byte) []byte {
	be := binary.BigEndian
	const hdr = 10
	out := make([]byte, hdr+len(paint))
	out[0] = 26
	putOffset24(out[1:4], hdr)
	be.PutUint16(out[4:6], uint16(toF2Dot14(angle)))
	be.PutUint16(out[6:8], uint16(cx))
	be.PutUint16(out[8:10], uint16(cy))
	copy(out[hdr:], paint)
	return out
}

func encodePaintSkew(xSkew, ySkew float64, paint []byte) []byte {
	be := binary.BigEndian
	const hdr = 8
	out := make([]byte, hdr+len(paint))
	out[0] = 28
	putOffset24(out[1:4], hdr)
	be.PutUint16(out[4:6], uint16(toF2Dot14(xSkew)))
	be.PutUint16(out[6:8], uint16(toF2Dot14(ySkew)))
	copy(out[hdr:], paint)
	return out
}

func encodePaintComposite(mode tables.CompositeMode, srcPaint, backdropPaint []byte) []byte {
	const hdr = 8
	srcOff := hdr
	backdropOff := hdr + len(srcPaint)
	out := make([]byte, backdropOff+len(backdropPaint))
	out[0] = 32
	putOffset24(out[1:4], uint32(srcOff))
	out[4] = byte(mode)
	putOffset24(out[5:8], uint32(backdropOff))
	copy(out[srcOff:], srcPaint)
	copy(out[backdropOff:], backdropPaint)
	return out
}

func (b *colr1Builder) buildCOLR() []byte {
	be := binary.BigEndian
	sort.Slice(b.baseGlyphs, func(i, j int) bool {
		return b.baseGlyphs[i].gid < b.baseGlyphs[j].gid
	})
	sort.Slice(b.clips, func(i, j int) bool {
		return b.clips[i].startGID < b.clips[j].startGID
	})

	const headerSize = 34
	var buf []byte
	buf = append(buf, make([]byte, headerSize)...)
	be.PutUint16(buf[0:2], 1) // version 1

	// BaseGlyphList
	baseListOff := uint32(len(buf))
	bglHeaderSize := 4 + len(b.baseGlyphs)*6
	bgl := make([]byte, bglHeaderSize)
	be.PutUint32(bgl[0:4], uint32(len(b.baseGlyphs)))
	var bglPayloads []byte
	for i, bg := range b.baseGlyphs {
		recOff := 4 + i*6
		be.PutUint16(bgl[recOff:recOff+2], bg.gid)
		be.PutUint32(bgl[recOff+2:recOff+6], uint32(bglHeaderSize+len(bglPayloads)))
		bglPayloads = append(bglPayloads, bg.paint...)
	}
	buf = append(buf, bgl...)
	buf = append(buf, bglPayloads...)

	// LayerList
	var layerListOff uint32
	if len(b.layers) > 0 {
		layerListOff = uint32(len(buf))
		llHeaderSize := 4 + len(b.layers)*4
		ll := make([]byte, llHeaderSize)
		be.PutUint32(ll[0:4], uint32(len(b.layers)))
		var llPayloads []byte
		for i, lp := range b.layers {
			be.PutUint32(ll[4+i*4:8+i*4], uint32(llHeaderSize+len(llPayloads)))
			llPayloads = append(llPayloads, lp...)
		}
		buf = append(buf, ll...)
		buf = append(buf, llPayloads...)
	}

	// ClipList
	var clipListOff uint32
	if len(b.clips) > 0 {
		clipListOff = uint32(len(buf))
		clHeaderSize := 5 + len(b.clips)*7
		cl := make([]byte, clHeaderSize)
		cl[0] = 1
		be.PutUint32(cl[1:5], uint32(len(b.clips)))
		var clPayloads []byte
		for i, c := range b.clips {
			recOff := 5 + i*7
			be.PutUint16(cl[recOff:recOff+2], c.startGID)
			be.PutUint16(cl[recOff+2:recOff+4], c.endGID)
			putOffset24(cl[recOff+4:recOff+7], uint32(clHeaderSize+len(clPayloads)))
			box := make([]byte, 9)
			box[0] = 1
			be.PutUint16(box[1:3], uint16(c.xMin))
			be.PutUint16(box[3:5], uint16(c.yMin))
			be.PutUint16(box[5:7], uint16(c.xMax))
			be.PutUint16(box[7:9], uint16(c.yMax))
			clPayloads = append(clPayloads, box...)
		}
		buf = append(buf, cl...)
		buf = append(buf, clPayloads...)
	}

	be.PutUint32(buf[14:18], baseListOff)
	be.PutUint32(buf[18:22], layerListOff)
	be.PutUint32(buf[22:26], clipListOff)
	return buf
}

func buildCPAL(palette []color.NRGBA) []byte {
	be := binary.BigEndian
	cpal := make([]byte, 12+2+4*len(palette))
	be.PutUint16(cpal[0:2], 0)
	be.PutUint16(cpal[2:4], uint16(len(palette)))
	be.PutUint16(cpal[4:6], 1)
	be.PutUint16(cpal[6:8], uint16(len(palette)))
	be.PutUint32(cpal[8:12], 14)
	be.PutUint16(cpal[12:14], 0)
	for i, c := range palette {
		off := 14 + i*4
		cpal[off+0] = c.B
		cpal[off+1] = c.G
		cpal[off+2] = c.R
		cpal[off+3] = c.A
	}
	return cpal
}

func registerCOLRv1Font(t *testing.T, ch rune, baseGID uint16, b *colr1Builder, palette []color.NRGBA) (*FontRegistry, FontID) {
	t.Helper()
	ttf := makeMappedTTF(t, goregular.TTF, map[rune]uint16{ch: baseGID},
		ot.Table{Tag: ot.MustNewTag("COLR"), Content: b.buildCOLR()},
		ot.Table{Tag: ot.MustNewTag("CPAL"), Content: buildCPAL(palette)},
	)
	reg := NewFontRegistry()
	id, err := reg.RegisterFallbackTTF(ttf)
	if err != nil {
		t.Fatalf("RegisterFallbackTTF: %v", err)
	}
	if !reg.lookup(id).isColor {
		t.Fatal("expected COLRv1 font to be detected as color font")
	}
	return reg, id
}

func glyphOutlineBox(t *testing.T, gid uint16) (minX, minY, maxX, maxY int16) {
	t.Helper()
	src, err := readSingleFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face := font.NewFace(src.font)
	outline, ok := face.GlyphDataOutline(font.GID(gid))
	if !ok || len(outline.Segments) == 0 {
		t.Fatalf("missing outline for gid %d", gid)
	}
	x0, y0, x1, y1 := outlineBounds(outline.Segments)
	return int16(math.Floor(float64(x0))), int16(math.Floor(float64(y0))),
		int16(math.Ceil(float64(x1))), int16(math.Ceil(float64(y1)))
}

func assertColorBitmapGutter(t *testing.T, bmp GlyphBitmap) {
	t.Helper()
	if !bmp.IsColor {
		t.Fatal("expected IsColor=true")
	}
	if bmp.Width < 3 || bmp.Height < 3 {
		t.Fatalf("bitmap too small for 1px gutter: %dx%d", bmp.Width, bmp.Height)
	}
	if len(bmp.Pixels) != bmp.Width*bmp.Height*4 {
		t.Fatalf("unexpected pixel buffer len=%d for %dx%d", len(bmp.Pixels), bmp.Width, bmp.Height)
	}
	for x := range bmp.Width {
		topOff := x * 4
		botOff := ((bmp.Height-1)*bmp.Width + x) * 4
		if bmp.Pixels[topOff+3] != 0 || bmp.Pixels[botOff+3] != 0 {
			t.Fatalf("non-transparent horizontal gutter at x=%d: topA=%d botA=%d", x, bmp.Pixels[topOff+3], bmp.Pixels[botOff+3])
		}
	}
	for y := range bmp.Height {
		leftOff := (y * bmp.Width) * 4
		rightOff := (y*bmp.Width + bmp.Width - 1) * 4
		if bmp.Pixels[leftOff+3] != 0 || bmp.Pixels[rightOff+3] != 0 {
			t.Fatalf("non-transparent vertical gutter at y=%d: leftA=%d rightA=%d", y, bmp.Pixels[leftOff+3], bmp.Pixels[rightOff+3])
		}
	}
}

func colorCentroid(bmp GlyphBitmap) (cx, cy, mass float64) {
	for y := range bmp.Height {
		for x := range bmp.Width {
			a := float64(bmp.Pixels[(y*bmp.Width+x)*4+3])
			if a == 0 {
				continue
			}
			mass += a
			cx += a * (float64(bmp.BearingX) + float64(x) + 0.5)
			cy += a * (-float64(bmp.BearingY) + float64(y) + 0.5)
		}
	}
	if mass > 0 {
		cx /= mass
		cy /= mass
	}
	return cx, cy, mass
}

func TestCOLRv1SolidLayers(t *testing.T) {
	withGoRasterizer(t)
	baseGID := lookupGID(t, goregular.TTF, 'O')
	layer1GID := lookupGID(t, goregular.TTF, 'H')
	layer2GID := lookupGID(t, goregular.TTF, 'I')

	var b colr1Builder
	first := b.addLayer(encodePaintGlyph(layer1GID, encodePaintSolid(0, 1.0)))
	b.addLayer(encodePaintGlyph(layer2GID, encodePaintSolid(1, 0.75)))
	b.addBaseGlyph(baseGID, encodePaintColrLayers(2, first))

	palette := []color.NRGBA{
		{R: 235, G: 45, B: 30, A: 255},
		{R: 30, G: 130, B: 245, A: 255},
	}
	reg, id := registerCOLRv1Font(t, '🎨', baseGID, &b, palette)

	bmp, ok := RasterizeGlyph(reg, id, baseGID, 48, 24, 0)
	if !ok {
		t.Fatal("RasterizeGlyph failed")
	}
	assertColorBitmapGutter(t, bmp)
	if bmp.BearingY <= 0 {
		t.Fatalf("expected positive BearingY, got %g", bmp.BearingY)
	}

	var hasRed, hasStraightBlue bool
	for i := 0; i < len(bmp.Pixels); i += 4 {
		pr, pg, pb, pa := bmp.Pixels[i], bmp.Pixels[i+1], bmp.Pixels[i+2], bmp.Pixels[i+3]
		if pa > 200 && pr > 200 && pb < 50 {
			hasRed = true
		}
		// Straight RGBA invariant: even at alpha ~191 (0.75 * 255), B channel stays near 245 (> R/G).
		if pa > 150 && pa < 220 && pb > 210 && pr < 60 && pg < 160 {
			hasStraightBlue = true
		}
	}
	if !hasRed || !hasStraightBlue {
		t.Fatalf("missing expected straight-alpha layer colors: hasRed=%t hasStraightBlue=%t", hasRed, hasStraightBlue)
	}
}

func TestCOLRv1LinearGradient(t *testing.T) {
	withGoRasterizer(t)
	gid := lookupGID(t, goregular.TTF, 'M')
	x0, y0, x1, y1 := glyphOutlineBox(t, gid)
	midX := (x0 + x1) / 2
	q1X := x0 + (x1-x0)/4
	q3X := x0 + 3*(x1-x0)/4

	palette := []color.NRGBA{
		{R: 255, G: 0, B: 0, A: 255},
		{R: 0, G: 0, B: 255, A: 255},
	}
	stops := []testStop{
		{offset: 0, paletteIndex: 0, alpha: 1},
		{offset: 1, paletteIndex: 1, alpha: 1},
	}

	for _, extend := range []tables.Extend{tables.ExtendPad, tables.ExtendRepeat, tables.ExtendReflect} {
		t.Run([]string{"Pad", "Repeat", "Reflect"}[extend], func(t *testing.T) {
			var b colr1Builder
			cl := encodeColorLine(extend, stops)
			// Narrow gradient span [q1X .. q3X] so outer quarters exercise Extend modes.
			paint := encodePaintGlyph(gid, encodePaintLinearGradient(cl, q1X, y0, q3X, y0, q1X, y1))
			b.addBaseGlyph(gid, paint)
			b.addClipBox(gid, gid, x0, y0, x1, y1)

			reg, id := registerCOLRv1Font(t, '🌈', gid, &b, palette)
			bmp, ok := RasterizeGlyph(reg, id, gid, 64, 32, 0)
			if !ok {
				t.Fatal("RasterizeGlyph failed")
			}
			assertColorBitmapGutter(t, bmp)

			var leftRed, rightBlue, midMix int
			for py := 1; py < bmp.Height-1; py++ {
				for px := 1; px < bmp.Width-1; px++ {
					off := (py*bmp.Width + px) * 4
					pr, pg, pb, pa := bmp.Pixels[off], bmp.Pixels[off+1], bmp.Pixels[off+2], bmp.Pixels[off+3]
					if pa < 230 {
						continue
					}
					fx := (float64(bmp.BearingX) + float64(px) + 0.5) * 2048.0 / 64.0
					if fx < float64(q1X) && extend == tables.ExtendPad && pr > 230 && pb < 25 {
						leftRed++
					}
					if fx > float64(q3X) && extend == tables.ExtendPad && pb > 230 && pr < 25 {
						rightBlue++
					}
					if math.Abs(fx-float64(midX)) < 120 && pr > 70 && pb > 70 && pg < 30 {
						midMix++
					}
				}
			}
			if extend == tables.ExtendPad && (leftRed == 0 || rightBlue == 0 || midMix == 0) {
				t.Fatalf("Pad gradient ramp check failed: leftRed=%d midMix=%d rightBlue=%d", leftRed, midMix, rightBlue)
			}
			// For Repeat over [q1X..q3X], at fx > q3X (t in (1, 1.5]), color wraps back to red-dominant!
			if extend == tables.ExtendRepeat {
				var wrappedRed int
				for py := 1; py < bmp.Height-1; py++ {
					for px := 1; px < bmp.Width-1; px++ {
						off := (py*bmp.Width + px) * 4
						pr, pb, pa := bmp.Pixels[off], bmp.Pixels[off+2], bmp.Pixels[off+3]
						fx := (float64(bmp.BearingX) + float64(px) + 0.5) * 2048.0 / 64.0
						if pa > 230 && fx > float64(q3X)+30 && fx < float64(q3X)+150 && pr > 180 && pb < 80 {
							wrappedRed++
						}
					}
				}
				if wrappedRed == 0 {
					t.Fatal("Repeat gradient did not wrap back to red past p1")
				}
			}
			// For Reflect over [q1X..q3X], just past q3X (t slightly > 1), reflected color stays blue-dominant!
			if extend == tables.ExtendReflect {
				var reflectedBlue int
				for py := 1; py < bmp.Height-1; py++ {
					for px := 1; px < bmp.Width-1; px++ {
						off := (py*bmp.Width + px) * 4
						pr, pb, pa := bmp.Pixels[off], bmp.Pixels[off+2], bmp.Pixels[off+3]
						fx := (float64(bmp.BearingX) + float64(px) + 0.5) * 2048.0 / 64.0
						if pa > 230 && fx > float64(q3X)+20 && fx < float64(q3X)+120 && pb > 180 && pr < 80 {
							reflectedBlue++
						}
					}
				}
				if reflectedBlue == 0 {
					t.Fatal("Reflect gradient did not reflect blue past p1")
				}
			}
		})
	}
}

func TestCOLRv1RadialGradient(t *testing.T) {
	withGoRasterizer(t)
	gid := lookupGID(t, goregular.TTF, 'H')
	x0, y0, x1, y1 := glyphOutlineBox(t, gid)
	cx := (x0 + x1) / 2
	cy := (y0 + y1) / 2
	outerR := uint16(max(x1-x0, y1-y0) / 2)

	palette := []color.NRGBA{
		{R: 255, G: 240, B: 0, A: 255}, // yellow center
		{R: 20, G: 40, B: 220, A: 255}, // blue outer
	}
	cl := encodeColorLine(tables.ExtendPad, []testStop{
		{offset: 0, paletteIndex: 0, alpha: 1},
		{offset: 1, paletteIndex: 1, alpha: 1},
	})

	for _, tc := range []struct {
		name string
		dx   int16
	}{
		{"Concentric", 0},
		{"OffCenter", (x1 - x0) / 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b colr1Builder
			paint := encodePaintGlyph(gid, encodePaintRadialGradient(cl, cx, cy, 40, cx+tc.dx, cy, outerR))
			b.addBaseGlyph(gid, paint)
			reg, id := registerCOLRv1Font(t, '☀', gid, &b, palette)

			bmp, ok := RasterizeGlyph(reg, id, gid, 64, 32, 0)
			if !ok {
				t.Fatal("RasterizeGlyph failed")
			}
			assertColorBitmapGutter(t, bmp)

			var centerYellow, outerBlue int
			for py := 1; py < bmp.Height-1; py++ {
				for px := 1; px < bmp.Width-1; px++ {
					off := (py*bmp.Width + px) * 4
					pr, pg, pb, pa := bmp.Pixels[off], bmp.Pixels[off+1], bmp.Pixels[off+2], bmp.Pixels[off+3]
					if pa < 230 {
						continue
					}
					fx := (float64(bmp.BearingX) + float64(px) + 0.5) * 2048.0 / 64.0
					fy := -(-float64(bmp.BearingY) + float64(py) + 0.5) * 2048.0 / 64.0
					dist := math.Hypot(fx-float64(cx), fy-float64(cy))
					if dist < 250 && pr > 180 && pg > 160 && pb < 90 {
						centerYellow++
					}
					if dist > float64(outerR)*0.85 && pb > 170 && pr < 90 {
						outerBlue++
					}
				}
			}
			if centerYellow == 0 || outerBlue == 0 {
				t.Fatalf("%s radial gradient missing expected colors: centerYellow=%d outerBlue=%d", tc.name, centerYellow, outerBlue)
			}
		})
	}
}

func TestCOLRv1SweepGradient(t *testing.T) {
	withGoRasterizer(t)
	gid := lookupGID(t, goregular.TTF, 'O')
	x0, y0, x1, y1 := glyphOutlineBox(t, gid)
	cx := (x0 + x1) / 2
	cy := (y0 + y1) / 2

	palette := []color.NRGBA{
		{R: 255, G: 0, B: 0, A: 255},   // 0 deg (+X) -> red
		{R: 0, G: 255, B: 0, A: 255},   // 90 deg (+Y) -> green
		{R: 0, G: 0, B: 255, A: 255},   // 180 deg (-X) -> blue
		{R: 255, G: 255, B: 0, A: 255}, // 270 deg (-Y) -> yellow
	}
	cl := encodeColorLine(tables.ExtendPad, []testStop{
		{offset: 0.0, paletteIndex: 0, alpha: 1},
		{offset: 0.25, paletteIndex: 1, alpha: 1},
		{offset: 0.5, paletteIndex: 2, alpha: 1},
		{offset: 0.75, paletteIndex: 3, alpha: 1},
		{offset: 1.0, paletteIndex: 0, alpha: 1},
	})
	var b colr1Builder
	// StartAngle = -1.0 -> 0 deg, EndAngle = +1.0 -> 360 deg.
	b.addBaseGlyph(gid, encodePaintGlyph(gid, encodePaintSweepGradient(cl, cx, cy, -1.0, 1.0)))

	reg, id := registerCOLRv1Font(t, '🌀', gid, &b, palette)
	bmp, ok := RasterizeGlyph(reg, id, gid, 64, 32, 0)
	if !ok {
		t.Fatal("RasterizeGlyph failed")
	}
	assertColorBitmapGutter(t, bmp)

	var qRightRed, qTopGreen, qLeftBlue, qBotYellow bool
	for py := 1; py < bmp.Height-1; py++ {
		for px := 1; px < bmp.Width-1; px++ {
			off := (py*bmp.Width + px) * 4
			pr, pg, pb, pa := bmp.Pixels[off], bmp.Pixels[off+1], bmp.Pixels[off+2], bmp.Pixels[off+3]
			if pa < 230 {
				continue
			}
			fx := (float64(bmp.BearingX) + float64(px) + 0.5) * 2048.0 / 64.0
			fy := -(-float64(bmp.BearingY) + float64(py) + 0.5) * 2048.0 / 64.0
			dx, dy := fx-float64(cx), fy-float64(cy)
			if dx > 200 && math.Abs(dy) < 100 && pr > 200 && pg < 80 && pb < 80 {
				qRightRed = true
			}
			if dy > 200 && math.Abs(dx) < 150 && pg > 200 && pr < 80 && pb < 80 {
				qTopGreen = true
			}
			if dx < -200 && math.Abs(dy) < 100 && pb > 200 && pr < 80 && pg < 80 {
				qLeftBlue = true
			}
			if dy < -200 && math.Abs(dx) < 150 && pr > 200 && pg > 200 && pb < 80 {
				qBotYellow = true
			}
		}
	}
	if !qRightRed || !qTopGreen || !qLeftBlue || !qBotYellow {
		t.Fatalf("sweep quadrant mismatch: rightRed=%t topGreen=%t leftBlue=%t botYellow=%t",
			qRightRed, qTopGreen, qLeftBlue, qBotYellow)
	}
}

func TestCOLRv1Transforms(t *testing.T) {
	withGoRasterizer(t)
	gid := lookupGID(t, goregular.TTF, 'I')
	x0, y0, x1, y1 := glyphOutlineBox(t, gid)
	cx := (x0 + x1) / 2
	cy := (y0 + y1) / 2
	palette := []color.NRGBA{{R: 40, G: 200, B: 90, A: 255}}

	var baseB colr1Builder
	baseB.addBaseGlyph(gid, encodePaintGlyph(gid, encodePaintSolid(0, 1)))
	baseReg, baseID := registerCOLRv1Font(t, 'A', gid, &baseB, palette)
	baseBmp, ok := RasterizeGlyph(baseReg, baseID, gid, 64, 32, 0)
	if !ok {
		t.Fatal("base rasterize failed")
	}
	baseCX, baseCY, baseMass := colorCentroid(baseBmp)

	t.Run("Translate", func(t *testing.T) {
		var b colr1Builder
		const dxFU = 640
		b.addBaseGlyph(gid, encodePaintTranslate(dxFU, 0, encodePaintGlyph(gid, encodePaintSolid(0, 1))))
		reg, id := registerCOLRv1Font(t, 'B', gid, &b, palette)
		bmp, ok := RasterizeGlyph(reg, id, gid, 64, 32, 0)
		if !ok {
			t.Fatal("translate rasterize failed")
		}
		assertColorBitmapGutter(t, bmp)
		tx, ty, _ := colorCentroid(bmp)
		wantDX := float64(dxFU) * 64.0 / 2048.0
		if math.Abs((tx-baseCX)-wantDX) > 0.5 || math.Abs(ty-baseCY) > 0.5 {
			t.Fatalf("translate centroid shift=(%.2f, %.2f), want (%.2f, 0)", tx-baseCX, ty-baseCY, wantDX)
		}
	})

	t.Run("ScaleAroundCenter", func(t *testing.T) {
		var b colr1Builder
		b.addBaseGlyph(gid, encodePaintScaleAroundCenter(1.5, 1.5, cx, cy, encodePaintGlyph(gid, encodePaintSolid(0, 1))))
		reg, id := registerCOLRv1Font(t, 'C', gid, &b, palette)
		bmp, ok := RasterizeGlyph(reg, id, gid, 64, 32, 0)
		if !ok {
			t.Fatal("scale rasterize failed")
		}
		assertColorBitmapGutter(t, bmp)
		sx, sy, mass := colorCentroid(bmp)
		if mass <= baseMass*1.8 {
			t.Fatalf("scaled mass=%.0f, expected > 1.8x baseMass=%.0f", mass, baseMass)
		}
		if math.Abs(sx-baseCX) > 1.0 || math.Abs(sy-baseCY) > 1.0 {
			t.Fatalf("scale around center shifted centroid from (%.2f, %.2f) to (%.2f, %.2f)", baseCX, baseCY, sx, sy)
		}
	})

	t.Run("RotateAroundCenter", func(t *testing.T) {
		var b colr1Builder
		// 0.5 * 180 deg = 90 deg CCW -> tall 'I' becomes horizontal!
		b.addBaseGlyph(gid, encodePaintRotateAroundCenter(0.5, cx, cy, encodePaintGlyph(gid, encodePaintSolid(0, 1))))
		reg, id := registerCOLRv1Font(t, 'D', gid, &b, palette)
		bmp, ok := RasterizeGlyph(reg, id, gid, 64, 32, 0)
		if !ok {
			t.Fatal("rotate rasterize failed")
		}
		assertColorBitmapGutter(t, bmp)
		if bmp.Width <= bmp.Height {
			t.Fatalf("expected 90deg rotated 'I' to be wider than tall, got %dx%d", bmp.Width, bmp.Height)
		}
	})

	t.Run("AffineTransform", func(t *testing.T) {
		var b colr1Builder
		b.addBaseGlyph(gid, encodePaintTransform(1, 0, 0, 1, 0, 320, encodePaintGlyph(gid, encodePaintSolid(0, 1))))
		reg, id := registerCOLRv1Font(t, 'E', gid, &b, palette)
		bmp, ok := RasterizeGlyph(reg, id, gid, 64, 32, 0)
		if !ok {
			t.Fatal("transform rasterize failed")
		}
		assertColorBitmapGutter(t, bmp)
		_, ty, _ := colorCentroid(bmp)
		wantDY := -320.0 * 64.0 / 2048.0 // Y-up +320 shifts screen Y upward (negative screen Y)
		if math.Abs((ty-baseCY)-wantDY) > 0.5 {
			t.Fatalf("affine dy shift=%.2f, want %.2f", ty-baseCY, wantDY)
		}
	})

	t.Run("Skew", func(t *testing.T) {
		var b colr1Builder
		b.addBaseGlyph(gid, encodePaintSkew(0.25, 0, encodePaintGlyph(gid, encodePaintSolid(0, 1))))
		reg, id := registerCOLRv1Font(t, 'F', gid, &b, palette)
		bmp, ok := RasterizeGlyph(reg, id, gid, 64, 32, 0)
		if !ok {
			t.Fatal("skew rasterize failed")
		}
		assertColorBitmapGutter(t, bmp)
		if bmp.Width <= baseBmp.Width {
			t.Fatalf("expected skewed 'I' width (%d) > unskewed (%d)", bmp.Width, baseBmp.Width)
		}
	})
}

func TestCOLRv1CompositeModes(t *testing.T) {
	withGoRasterizer(t)
	backdropGID := lookupGID(t, goregular.TTF, 'O')
	sourceGID := lookupGID(t, goregular.TTF, 'H')

	palette := []color.NRGBA{
		{R: 255, G: 0, B: 0, A: 255}, // 0: red source
		{R: 0, G: 0, B: 255, A: 255}, // 1: blue backdrop
		{R: 200, G: 200, B: 0, A: 255},
		{R: 0, G: 200, B: 200, A: 255},
	}

	buildComposite := func(mode tables.CompositeMode, srcPal, dstPal uint16) GlyphBitmap {
		var b colr1Builder
		srcPaint := encodePaintGlyph(sourceGID, encodePaintSolid(srcPal, 1))
		dstPaint := encodePaintGlyph(backdropGID, encodePaintSolid(dstPal, 1))
		b.addBaseGlyph(backdropGID, encodePaintComposite(mode, srcPaint, dstPaint))
		reg, id := registerCOLRv1Font(t, '✨', backdropGID, &b, palette)
		bmp, ok := RasterizeGlyph(reg, id, backdropGID, 48, 24, 0)
		if !ok {
			t.Fatalf("composite mode %d failed", mode)
		}
		assertColorBitmapGutter(t, bmp)
		return bmp
	}

	srcOver := buildComposite(tables.CompositeSrcOver, 0, 1)
	srcIn := buildComposite(tables.CompositeSrcIn, 0, 1)
	srcOut := buildComposite(tables.CompositeSrcOut, 0, 1)
	destOut := buildComposite(tables.CompositeDestOut, 0, 1)
	multiply := buildComposite(tables.CompositeMultiply, 2, 3)
	screen := buildComposite(tables.CompositeScreen, 2, 3)

	countChannels := func(bmp GlyphBitmap) (redOnly, blueOnly, greenOverlap, yellowCyan int) {
		for i := 0; i < len(bmp.Pixels); i += 4 {
			r, g, b, a := bmp.Pixels[i], bmp.Pixels[i+1], bmp.Pixels[i+2], bmp.Pixels[i+3]
			if a < 200 {
				continue
			}
			if r > 200 && g < 50 && b < 50 {
				redOnly++
			}
			if b > 200 && r < 50 && g < 50 {
				blueOnly++
			}
			if g > 150 && r < 50 && b < 50 {
				greenOverlap++
			}
			if r > 180 && g > 180 && b > 180 {
				yellowCyan++
			}
		}
		return
	}

	rOver, bOver, _, _ := countChannels(srcOver)
	if rOver == 0 || bOver == 0 {
		t.Fatalf("SrcOver should retain both red source and blue backdrop: red=%d blue=%d", rOver, bOver)
	}

	rIn, bIn, _, _ := countChannels(srcIn)
	if rIn == 0 || bIn > 0 {
		t.Fatalf("SrcIn should clip red source to backdrop with zero blue: red=%d blue=%d", rIn, bIn)
	}

	rOut, bOut, _, _ := countChannels(srcOut)
	if rOut == 0 || bOut > 0 {
		t.Fatalf("SrcOut should keep non-overlapping red source with zero blue: red=%d blue=%d", rOut, bOut)
	}

	rDOut, bDOut, _, _ := countChannels(destOut)
	if rDOut > 0 || bDOut == 0 {
		t.Fatalf("DestOut should punch out source from blue backdrop: red=%d blue=%d", rDOut, bDOut)
	}

	// Yellow (200,200,0) * Cyan (0,200,200) -> dark green overlap (~0,155,0)
	_, _, mulGreen, _ := countChannels(multiply)
	if mulGreen == 0 {
		t.Fatal("Multiply blend of yellow and cyan did not produce green overlap")
	}

	// Screen of yellow (200,200,0) + cyan (0,200,200) -> bright near-white overlap (200,243,200)
	_, _, _, scrWhite := countChannels(screen)
	if scrWhite == 0 {
		t.Fatal("Screen blend of yellow and cyan did not produce bright overlap")
	}
}

func TestCOLRv1RecursionDepthLimit(t *testing.T) {
	withGoRasterizer(t)
	g0 := lookupGID(t, goregular.TTF, 'O')
	g1 := lookupGID(t, goregular.TTF, 'H')

	var b colr1Builder
	b.addBaseGlyph(g0, encodePaintColrGlyph(g1))
	b.addBaseGlyph(g1, encodePaintColrGlyph(g0))
	b.addClipBox(g0, g0, 0, 0, 1000, 1000)

	reg, id := registerCOLRv1Font(t, '♾', g0, &b, []color.NRGBA{{R: 255, G: 0, B: 0, A: 255}})
	bmp, ok := RasterizeGlyph(reg, id, g0, 32, 16, 0)
	if !ok {
		t.Fatal("expected cyclic PaintColrGlyph with ClipBox to terminate cleanly")
	}
	assertColorBitmapGutter(t, bmp)

	// Without ClipBox, cyclic PaintColrGlyph has no PaintGlyph bounds: rasterizeCOLRv1Glyph returns false
	// and RasterizeGlyph terminates cleanly (falling back to the monochrome outline).
	var bNoClip colr1Builder
	bNoClip.addBaseGlyph(g0, encodePaintColrGlyph(g1))
	bNoClip.addBaseGlyph(g1, encodePaintColrGlyph(g0))
	reg2, id2 := registerCOLRv1Font(t, '♻', g0, &bNoClip, []color.NRGBA{{R: 255, G: 0, B: 0, A: 255}})
	rec2 := reg2.lookup(id2)
	face2 := rec2.newFace(16)
	colorData, okColor := face2.GlyphDataColor(font.GID(g0))
	if !okColor {
		t.Fatal("expected GlyphDataColor for cyclic glyph")
	}
	if _, ok := rasterizeCOLRv1Glyph(face2, font.GID(g0), colorData.Paint, 32, 0); ok {
		t.Fatal("expected cyclic PaintColrGlyph without ClipBox or outlines to return false")
	}
	if bmp2, ok := RasterizeGlyph(reg2, id2, g0, 32, 16, 0); !ok || bmp2.IsColor {
		t.Fatalf("expected clean outline fallback for cyclic glyph without ClipBox, got ok=%t isColor=%t", ok, bmp2.IsColor)
	}
}

func TestCOLRv1ColrGlyphAndVarFallbacks(t *testing.T) {
	withGoRasterizer(t)
	gBase := lookupGID(t, goregular.TTF, 'O')
	gRef := lookupGID(t, goregular.TTF, 'H')

	var b colr1Builder
	b.addBaseGlyph(gRef, encodePaintGlyph(gRef, encodePaintSolid(0, 1)))
	b.addBaseGlyph(gBase, encodePaintColrGlyph(gRef))

	palette := []color.NRGBA{
		{R: 20, G: 180, B: 230, A: 255},
		{R: 240, G: 90, B: 40, A: 255},
	}
	reg, id := registerCOLRv1Font(t, '🔗', gBase, &b, palette)
	bmp, ok := RasterizeGlyph(reg, id, gBase, 48, 24, 0)
	if !ok {
		t.Fatal("PaintColrGlyph failed")
	}
	assertColorBitmapGutter(t, bmp)
	var hasCyan bool
	for i := 0; i < len(bmp.Pixels); i += 4 {
		if bmp.Pixels[i+3] > 200 && bmp.Pixels[i+2] > 200 && bmp.Pixels[i] < 60 {
			hasCyan = true
			break
		}
	}
	if !hasCyan {
		t.Fatal("PaintColrGlyph did not render referenced glyph's cyan color")
	}

	// Verify Var* paint nodes execute identically to non-Var nodes when no deltas are active.
	rec := reg.lookup(id)
	face := rec.newFace(24)
	face.COLR = &tables.COLR1{}
	face.CPAL = font.CPAL{{{Red: 240, Green: 90, Blue: 40, Alpha: 255}, {Red: 40, Green: 120, Blue: 240, Alpha: 255}}}

	varCl := tables.VarColorLine{
		Extend: tables.ExtendPad,
		ColorStops: []tables.VarColorStop{
			{StopOffset: 0, PaletteIndex: 0, Alpha: tables.NewCoord(1), VarIndexBase: 0xFFFFFFFF},
			{StopOffset: tables.NewCoord(1), PaletteIndex: 1, Alpha: tables.NewCoord(1), VarIndexBase: 0xFFFFFFFF},
		},
	}
	x0, y0, x1, y1 := glyphOutlineBox(t, gRef)
	varPaints := []tables.PaintTable{
		tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintVarSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1), VarIndexBase: 0xFFFFFFFF}},
		tables.PaintVarTranslate{Dx: 40, Dy: 20, VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintVarLinearGradient{ColorLine: varCl, X0: x0, Y0: y0, X1: x1, Y1: y0, X2: x0, Y2: y1, VarIndexBase: 0xFFFFFFFF}}},
		tables.PaintVarScale{ScaleX: tables.NewCoord(1), ScaleY: tables.NewCoord(1), VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintVarRadialGradient{ColorLine: varCl, X0: (x0 + x1) / 2, Y0: (y0 + y1) / 2, Radius0: 10, X1: (x0 + x1) / 2, Y1: (y0 + y1) / 2, Radius1: 500, VarIndexBase: 0xFFFFFFFF}}},
		tables.PaintVarScaleAroundCenter{ScaleX: tables.NewCoord(1), ScaleY: tables.NewCoord(1), CenterX: x0, CenterY: y0, VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintVarSweepGradient{ColorLine: varCl, CenterX: (x0 + x1) / 2, CenterY: (y0 + y1) / 2, StartAngle: tables.NewCoord(-1), EndAngle: tables.NewCoord(1), VarIndexBase: 0xFFFFFFFF}}},
		tables.PaintVarScaleUniform{Scale: tables.NewCoord(1), VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1)}}},
		tables.PaintVarScaleUniformAroundCenter{Scale: tables.NewCoord(1), CenterX: x0, CenterY: y0, VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1)}}},
		tables.PaintVarRotate{Angle: tables.NewCoord(0.25), VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1)}}},
		tables.PaintVarRotateAroundCenter{Angle: tables.NewCoord(0.25), CenterX: x0, CenterY: y0, VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1)}}},
		tables.PaintVarSkew{XSkewAngle: tables.NewCoord(0.1), YSkewAngle: 0, VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1)}}},
		tables.PaintVarSkewAroundCenter{XSkewAngle: tables.NewCoord(0.1), YSkewAngle: 0, CenterX: x0, CenterY: y0, VarIndexBase: 0xFFFFFFFF, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1)}}},
		tables.PaintVarTransform{Transform: tables.VarAffine2x3{Xx: 1, Yy: 1, VarIndexBase: 0xFFFFFFFF}, Paint: tables.PaintGlyph{GlyphID: gRef, Paint: tables.PaintSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1)}}},
	}
	for idx, vp := range varPaints {
		vbmp, vok := rasterizeCOLRv1Glyph(face, font.GID(gRef), vp, 32, 0)
		if !vok {
			t.Fatalf("Var paint[%d] failed", idx)
		}
		assertColorBitmapGutter(t, vbmp)
	}
}

func TestCOLRv1AllCompositeModesSmoke(t *testing.T) {
	withGoRasterizer(t)
	gO := lookupGID(t, goregular.TTF, 'O')
	gH := lookupGID(t, goregular.TTF, 'H')
	src, err := readSingleFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face := font.NewFace(src.font)
	face.COLR = &tables.COLR1{}
	face.CPAL = font.CPAL{{
		{Red: 220, Green: 120, Blue: 40, Alpha: 200},
		{Red: 40, Green: 140, Blue: 220, Alpha: 200},
	}}

	srcPaint := tables.PaintGlyph{GlyphID: gH, Paint: tables.PaintSolid{PaletteIndex: 0, Alpha: tables.NewCoord(1)}}
	dstPaint := tables.PaintGlyph{GlyphID: gO, Paint: tables.PaintSolid{PaletteIndex: 1, Alpha: tables.NewCoord(1)}}

	for mode := tables.CompositeClear; mode <= tables.CompositeHslLuminosity; mode++ {
		bmp, ok := rasterizeCOLRv1Glyph(face, font.GID(gO), tables.PaintComposite{
			SourcePaint:   srcPaint,
			CompositeMode: mode,
			BackdropPaint: dstPaint,
		}, 32, 0)
		if !ok {
			t.Fatalf("CompositeMode %d failed", mode)
		}
		assertColorBitmapGutter(t, bmp)
	}
}

func BenchmarkRasterizeCOLRv1(b *testing.B) {
	nativeRasterizerOverride.Store(2)
	defer nativeRasterizerOverride.Store(0)

	baseGID := lookupGIDBench(b, goregular.TTF, 'O')
	layer1GID := lookupGIDBench(b, goregular.TTF, 'H')
	layer2GID := lookupGIDBench(b, goregular.TTF, 'I')

	var builder colr1Builder
	cl := encodeColorLine(tables.ExtendPad, []testStop{
		{offset: 0, paletteIndex: 0, alpha: 1},
		{offset: 1, paletteIndex: 1, alpha: 1},
	})
	first := builder.addLayer(encodePaintGlyph(baseGID, encodePaintLinearGradient(cl, 0, 0, 1200, 0, 0, 1200)))
	builder.addLayer(encodePaintGlyph(layer1GID, encodePaintRadialGradient(cl, 600, 600, 50, 600, 600, 700)))
	builder.addLayer(encodePaintTranslate(40, 20, encodePaintGlyph(layer2GID, encodePaintSolid(2, 0.9))))
	builder.addBaseGlyph(baseGID, encodePaintColrLayers(3, first))

	ttf := makeMappedTTFBench(b, goregular.TTF, map[rune]uint16{'🎨': baseGID},
		ot.Table{Tag: ot.MustNewTag("COLR"), Content: builder.buildCOLR()},
		ot.Table{Tag: ot.MustNewTag("CPAL"), Content: buildCPAL([]color.NRGBA{
			{R: 255, G: 80, B: 40, A: 255},
			{R: 40, G: 120, B: 255, A: 255},
			{R: 255, G: 220, B: 40, A: 255},
		})},
	)
	reg := NewFontRegistry()
	id, err := reg.RegisterFallbackTTF(ttf)
	if err != nil {
		b.Fatal(err)
	}
	if _, ok := RasterizeGlyph(reg, id, baseGID, 48, 24, 0); !ok {
		b.Fatal("warmup failed")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, ok := RasterizeGlyph(reg, id, baseGID, 48, 24, 0); !ok {
			b.Fatal("rasterization failed")
		}
	}
}

func lookupGIDBench(b *testing.B, ttf []byte, r rune) uint16 {
	b.Helper()
	src, err := readSingleFont(ttf)
	if err != nil {
		b.Fatal(err)
	}
	gid, ok := src.font.NominalGlyph(r)
	if !ok {
		b.Fatalf("missing rune %q", r)
	}
	return uint16(gid)
}

func makeMappedTTFBench(b *testing.B, baseTTF []byte, mappings map[rune]uint16, extraTables ...ot.Table) []byte {
	b.Helper()
	ld, err := ot.NewLoader(bytes.NewReader(baseTTF))
	if err != nil {
		b.Fatal(err)
	}
	extra := make(map[ot.Tag]ot.Table, len(extraTables)+1)
	for _, tbl := range extraTables {
		extra[tbl.Tag] = tbl
	}
	extra[ot.MustNewTag("cmap")] = ot.Table{Tag: ot.MustNewTag("cmap"), Content: buildCmapFormat12(mappings)}

	var tbls []ot.Table
	for _, tag := range ld.Tables() {
		if tbl, ok := extra[tag]; ok {
			tbls = append(tbls, tbl)
			delete(extra, tag)
			continue
		}
		raw, err := ld.RawTable(tag)
		if err != nil {
			b.Fatal(err)
		}
		tbls = append(tbls, ot.Table{Tag: tag, Content: raw})
	}
	for _, tbl := range extra {
		tbls = append(tbls, tbl)
	}
	return ot.WriteTTF(tbls)
}
