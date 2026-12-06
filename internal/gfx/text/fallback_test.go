package text

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/render"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/math/fixed"
)

// makeSingleRangeTTF clones baseTTF and replaces its cmap with a single format-4
// or format-12 mapping from the specified rune->glyph pairs so tests can construct
// deterministic, disjoint-coverage primary and fallback fonts on every OS.
func makeMappedTTF(t *testing.T, baseTTF []byte, mappings map[rune]uint16, extraTables ...ot.Table) []byte {
	t.Helper()
	loader, err := ot.NewLoader(bytes.NewReader(baseTTF))
	if err != nil {
		t.Fatalf("ot.NewLoader: %v", err)
	}
	extraTags := make(map[ot.Tag]bool, len(extraTables)+1)
	extraTags[ot.MustNewTag("cmap")] = true
	for _, et := range extraTables {
		extraTags[et.Tag] = true
	}
	var tables []ot.Table
	for _, tag := range loader.Tables() {
		if extraTags[tag] {
			continue
		}
		raw, err := loader.RawTable(tag)
		if err != nil {
			t.Fatalf("RawTable(%s): %v", tag, err)
		}
		tables = append(tables, ot.Table{Tag: tag, Content: raw})
	}
	tables = append(tables, ot.Table{
		Tag:     ot.MustNewTag("cmap"),
		Content: buildCmapFormat12(mappings),
	})
	tables = append(tables, extraTables...)
	return ot.WriteTTF(tables)
}

func buildCmapFormat12(mappings map[rune]uint16) []byte {
	type pair struct {
		r   uint32
		gid uint32
	}
	pairs := make([]pair, 0, len(mappings))
	for r, gid := range mappings {
		pairs = append(pairs, pair{r: uint32(r), gid: uint32(gid)})
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		if a.r < b.r {
			return -1
		}
		if a.r > b.r {
			return 1
		}
		return 0
	})
	// Header (4) + 1 encoding record (8) + format 12 header (16) + 12*N groups.
	subtableLen := 16 + 12*len(pairs)
	buf := make([]byte, 12+subtableLen)
	be := binary.BigEndian
	// cmap header: version=0, numTables=1
	be.PutUint16(buf[0:2], 0)
	be.PutUint16(buf[2:4], 1)
	// encoding record: platformID=3 (Windows), encodingID=10 (Unicode full), offset=12
	be.PutUint16(buf[4:6], 3)
	be.PutUint16(buf[6:8], 10)
	be.PutUint32(buf[8:12], 12)
	// format 12 subtable
	sub := buf[12:]
	be.PutUint16(sub[0:2], 12)
	be.PutUint16(sub[2:4], 0)
	be.PutUint32(sub[4:8], uint32(subtableLen))
	be.PutUint32(sub[8:12], 0)
	be.PutUint32(sub[12:16], uint32(len(pairs)))
	for i, p := range pairs {
		off := 16 + i*12
		be.PutUint32(sub[off:off+4], p.r)
		be.PutUint32(sub[off+4:off+8], p.r)
		be.PutUint32(sub[off+8:off+12], p.gid)
	}
	return buf
}

// buildSbixTable builds a valid OpenType 'sbix' table with one PNG strike at the
// given ppem for numGlyphs glyphs, populating glyphData for specific glyph IDs.
func buildSbixTable(numGlyphs int, ppem uint16, originX, originY int16, glyphPNGs map[uint16][]byte) []byte {
	be := binary.BigEndian
	// sbix header: version(2)=1, flags(2)=1, numStrikes(4)=1, strikeOffset(4)=12
	// strike header: ppem(2), ppi(2)=72, glyphDataOffsets[(numGlyphs+1)*4]
	strikeHeaderSize := 4 + (numGlyphs+1)*4
	var glyphBlob bytes.Buffer
	offsets := make([]uint32, numGlyphs+1)
	for gid := range numGlyphs {
		offsets[gid] = uint32(strikeHeaderSize + glyphBlob.Len())
		if pngData, ok := glyphPNGs[uint16(gid)]; ok {
			var hdr [8]byte
			be.PutUint16(hdr[0:2], uint16(originX))
			be.PutUint16(hdr[2:4], uint16(originY))
			copy(hdr[4:8], "png ")
			glyphBlob.Write(hdr[:])
			glyphBlob.Write(pngData)
		}
	}
	offsets[numGlyphs] = uint32(strikeHeaderSize + glyphBlob.Len())

	var out bytes.Buffer
	var sbixHdr [12]byte
	be.PutUint16(sbixHdr[0:2], 1)
	be.PutUint16(sbixHdr[2:4], 1)
	be.PutUint32(sbixHdr[4:8], 1)
	be.PutUint32(sbixHdr[8:12], 12)
	out.Write(sbixHdr[:])

	var strikeHdr [4]byte
	be.PutUint16(strikeHdr[0:2], ppem)
	be.PutUint16(strikeHdr[2:4], 72)
	out.Write(strikeHdr[:])

	var offBuf [4]byte
	for _, off := range offsets {
		be.PutUint32(offBuf[:], off)
		out.Write(offBuf[:])
	}
	out.Write(glyphBlob.Bytes())
	return out.Bytes()
}

func buildCOLRv0Tables(baseGID uint16, layers [][2]uint16, palette []color.NRGBA) (colr, cpal []byte) {
	be := binary.BigEndian
	// COLR v0 header (14 bytes):
	// version(2)=0, numBaseGlyphRecords(2)=1, baseGlyphRecordsOffset(4)=14,
	// layerRecordsOffset(4)=20, numLayerRecords(2)=len(layers)
	colr = make([]byte, 14+6+4*len(layers))
	be.PutUint16(colr[0:2], 0)
	be.PutUint16(colr[2:4], 1)
	be.PutUint32(colr[4:8], 14)
	be.PutUint32(colr[8:12], 20)
	be.PutUint16(colr[12:14], uint16(len(layers)))
	// BaseGlyphRecord: glyphID(2), firstLayerIndex(2), numLayers(2)
	be.PutUint16(colr[14:16], baseGID)
	be.PutUint16(colr[16:18], 0)
	be.PutUint16(colr[18:20], uint16(len(layers)))
	for i, l := range layers {
		off := 20 + i*4
		be.PutUint16(colr[off:off+2], l[0])
		be.PutUint16(colr[off+2:off+4], l[1])
	}

	// CPAL v0 header (12 bytes) + 1 palette index (2 bytes) + color records (4*N bytes, BGRA)
	cpal = make([]byte, 12+2+4*len(palette))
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
	return colr, cpal
}

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			switch {
			case x < w/2 && y < h/2:
				img.SetNRGBA(x, y, color.NRGBA{R: 240, G: 40, B: 30, A: 255})
			case x >= w/2 && y < h/2:
				img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 210, B: 60, A: 255})
			case x < w/2 && y >= h/2:
				img.SetNRGBA(x, y, color.NRGBA{R: 40, G: 110, B: 245, A: 200})
			default:
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func lookupGID(t *testing.T, ttf []byte, r rune) uint16 {
	t.Helper()
	src, err := readSingleFont(ttf)
	if err != nil {
		t.Fatalf("readSingleFont: %v", err)
	}
	gid, ok := src.font.NominalGlyph(r)
	if !ok {
		t.Fatalf("missing rune %q in base font", r)
	}
	return uint16(gid)
}

func TestPerRuneFallbackMultiFaceShaping(t *testing.T) {
	reg := NewFontRegistry()
	primaryMap := map[rune]uint16{
		' ': lookupGID(t, goregular.TTF, ' '),
		'H': lookupGID(t, goregular.TTF, 'H'),
		'i': lookupGID(t, goregular.TTF, 'i'),
		'!': lookupGID(t, goregular.TTF, '!'),
	}
	greekMap := map[rune]uint16{
		'α': lookupGID(t, gobold.TTF, 'a'),
		'β': lookupGID(t, gobold.TTF, 'b'),
	}
	mathMap := map[rune]uint16{
		'∑': lookupGID(t, gomono.TTF, 'M'),
		'∞': lookupGID(t, gomono.TTF, '8'),
	}

	primaryID, err := reg.RegisterTTF("test-primary", style.FontWeightNormal, false, makeMappedTTF(t, goregular.TTF, primaryMap))
	if err != nil {
		t.Fatal(err)
	}
	greekID, err := reg.RegisterFallbackTTF(makeMappedTTF(t, gobold.TTF, greekMap))
	if err != nil {
		t.Fatal(err)
	}
	mathID, err := reg.RegisterFallbackTTF(makeMappedTTF(t, gomono.TTF, mathMap))
	if err != nil {
		t.Fatal(err)
	}

	shaper := NewShaper(reg)
	c := style.S().FontFamily("test-primary").FontSize(16).Apply(style.DefaultStyle())
	line := shaper.ShapeGlyphs("Hi αβ ∑∞!", &c)

	seenFonts := make(map[FontID]int)
	for _, g := range line.Glyphs {
		if g.GlyphID == 0 {
			t.Fatalf("unexpected .notdef glyph in fallback line: %+v", line.Glyphs)
		}
		if g.Advance <= 0 {
			t.Fatalf("non-positive advance for glyph %+v", g)
		}
		seenFonts[g.FontID]++
	}
	if seenFonts[primaryID] == 0 || seenFonts[greekID] != 2 || seenFonts[mathID] != 2 {
		t.Fatalf("font ID distribution = %v; want primary(%d)>0, greek(%d)=2, math(%d)=2",
			seenFonts, primaryID, greekID, mathID)
	}
}

func TestLazyFallbackLoadsOnlyNeededFiles(t *testing.T) {
	dir := t.TempDir()
	greekPath := filepath.Join(dir, "greek.ttf")
	mathPath := filepath.Join(dir, "math.ttf")
	unusedPath := filepath.Join(dir, "unused-invalid.ttf")

	if err := os.WriteFile(greekPath, makeMappedTTF(t, gobold.TTF, map[rune]uint16{'α': lookupGID(t, gobold.TTF, 'a')}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mathPath, makeMappedTTF(t, gomono.TTF, map[rune]uint16{'∑': lookupGID(t, gomono.TTF, 'M')}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unusedPath, []byte("not a font"), 0600); err != nil {
		t.Fatal(err)
	}

	reg := NewFontRegistry()
	primaryID, err := reg.RegisterTTF("lazy-primary", style.FontWeightNormal, false, makeMappedTTF(t, goregular.TTF, map[rune]uint16{
		' ': lookupGID(t, goregular.TTF, ' '),
		'H': lookupGID(t, goregular.TTF, 'H'),
		'i': lookupGID(t, goregular.TTF, 'i'),
	}))
	if err != nil {
		t.Fatal(err)
	}
	reg.AddFallbackPaths(greekPath, mathPath, unusedPath)

	shaper := NewShaper(reg)
	c := style.S().FontFamily("lazy-primary").FontSize(14).Apply(style.DefaultStyle())

	// Pure primary-covered text must NOT parse any pending fallback file.
	ascii := shaper.ShapeGlyphs("Hi", &c)
	if len(reg.pendingFallback) != 3 {
		t.Fatalf("pendingFallback = %d after primary-only text; want 3", len(reg.pendingFallback))
	}
	for _, g := range ascii.Glyphs {
		if g.FontID != primaryID {
			t.Fatalf("primary-only glyph used font %d, want %d", g.FontID, primaryID)
		}
	}

	// Missing rune from first fallback must parse ONLY the first file.
	withGreek := shaper.ShapeGlyphs("Hi α", &c)
	if len(reg.pendingFallback) != 2 {
		t.Fatalf("pendingFallback = %d after Greek fallback; want 2", len(reg.pendingFallback))
	}
	if withGreek.Glyphs[len(withGreek.Glyphs)-1].FontID == primaryID {
		t.Fatal("Greek rune did not resolve to fallback font")
	}

	// Missing rune from second fallback parses second file while leaving third untouched.
	withMath := shaper.ShapeGlyphs("Hi α ∑", &c)
	if len(reg.pendingFallback) != 1 {
		t.Fatalf("pendingFallback = %d after math fallback; want 1", len(reg.pendingFallback))
	}
	last := withMath.Glyphs[len(withMath.Glyphs)-1]
	if last.FontID == primaryID || last.FontID == withGreek.Glyphs[len(withGreek.Glyphs)-1].FontID {
		t.Fatal("math rune did not resolve to second fallback font")
	}
}

func TestColorBitmapPNGRasterization(t *testing.T) {
	withGoRasterizer(t)
	emojiGID := lookupGID(t, goregular.TTF, 'W')
	pngBytes := makeTestPNG(t, 64, 64)
	src, err := readSingleFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	// Determine glyph count from maxp via a quick lookup.
	loader, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	maxpRaw, err := loader.RawTable(ot.MustNewTag("maxp"))
	if err != nil {
		t.Fatal(err)
	}
	numGlyphs := int(binary.BigEndian.Uint16(maxpRaw[4:6]))
	_ = src

	sbixData := buildSbixTable(numGlyphs, 64, 0, -8, map[uint16][]byte{
		emojiGID: pngBytes,
	})
	emojiTTF := makeMappedTTF(t, goregular.TTF, map[rune]uint16{
		'🚀': emojiGID,
	}, ot.Table{
		Tag:     ot.MustNewTag("sbix"),
		Content: sbixData,
	})

	reg := NewFontRegistry()
	ids, err := reg.RegisterFallbackTTC(emojiTTF)
	if err != nil || len(ids) != 1 {
		t.Fatalf("RegisterFallbackTTC(sbix) = (%v, %v); want 1 face", ids, err)
	}
	emojiFontID := ids[0]
	if !reg.lookup(emojiFontID).isColor {
		t.Fatal("expected sbix PNG font to be detected as color font")
	}

	shaper := NewShaper(reg)
	c := style.S().FontSize(16).Apply(style.DefaultStyle())
	line := shaper.ShapeGlyphs("Go 🚀", &c)
	var emojiGlyph *PositionedGlyph
	for i := range line.Glyphs {
		if line.Glyphs[i].FontID == emojiFontID {
			emojiGlyph = &line.Glyphs[i]
			break
		}
	}
	if emojiGlyph == nil {
		t.Fatalf("rocket emoji did not resolve to color fallback font %d: %+v", emojiFontID, line.Glyphs)
	}

	// Rasterize scaled (32ppem from 64ppem strike) and native (64ppem).
	for _, ppem := range []float32{32, 64} {
		bmp, ok := RasterizeGlyph(reg, emojiGlyph.FontID, emojiGlyph.GlyphID, ppem, 16, 0)
		if !ok {
			t.Fatalf("RasterizeGlyph at %gppem failed", ppem)
		}
		if !bmp.IsColor {
			t.Fatalf("expected IsColor=true at %gppem", ppem)
		}
		if bmp.Width != int(ppem) || bmp.Height != int(ppem) {
			t.Fatalf("dimensions at %gppem = %dx%d; want %dx%d", ppem, bmp.Width, bmp.Height, int(ppem), int(ppem))
		}
		if len(bmp.Pixels) != bmp.Width*bmp.Height*4 {
			t.Fatalf("pixel buffer len = %d; want %d", len(bmp.Pixels), bmp.Width*bmp.Height*4)
		}
		if bmp.BearingY <= 0 {
			t.Fatalf("expected positive BearingY above baseline, got %g", bmp.BearingY)
		}
		// Sample top-left (red), top-right (green), bottom-left (semi-transparent blue), bottom-right (transparent).
		pixelAt := func(x, y int) (r, g, b, a byte) {
			off := (y*bmp.Width + x) * 4
			return bmp.Pixels[off], bmp.Pixels[off+1], bmp.Pixels[off+2], bmp.Pixels[off+3]
		}
		r, g, b, a := pixelAt(bmp.Width/4, bmp.Height/4)
		if r < 200 || g > 80 || b > 80 || a < 250 {
			t.Fatalf("top-left pixel at %gppem = (%d,%d,%d,%d); want bright red", ppem, r, g, b, a)
		}
		r, g, b, a = pixelAt(3*bmp.Width/4, bmp.Height/4)
		if g < 180 || r > 80 || a < 250 {
			t.Fatalf("top-right pixel at %gppem = (%d,%d,%d,%d); want bright green", ppem, r, g, b, a)
		}
		r, g, b, a = pixelAt(bmp.Width/4, 3*bmp.Height/4)
		if b < 200 || a < 180 || a > 220 {
			t.Fatalf("bottom-left pixel at %gppem = (%d,%d,%d,%d); want straight semi-transparent blue", ppem, r, g, b, a)
		}
		r, g, b, a = pixelAt(3*bmp.Width/4, 3*bmp.Height/4)
		if a != 0 || r != 0 || g != 0 || b != 0 {
			t.Fatalf("bottom-right pixel at %gppem = (%d,%d,%d,%d); want transparent", ppem, r, g, b, a)
		}
	}
}

func TestColorCOLRv0Rasterization(t *testing.T) {
	baseGID := lookupGID(t, goregular.TTF, 'O')
	layer1GID := lookupGID(t, goregular.TTF, 'H')
	layer2GID := lookupGID(t, goregular.TTF, 'I')
	colr, cpal := buildCOLRv0Tables(baseGID, [][2]uint16{
		{layer1GID, 0},
		{layer2GID, 1},
	}, []color.NRGBA{
		{R: 230, G: 40, B: 30, A: 255},
		{R: 30, G: 120, B: 240, A: 255},
	})
	colrTTF := makeMappedTTF(t, goregular.TTF, map[rune]uint16{
		'🎨': baseGID,
	},
		ot.Table{Tag: ot.MustNewTag("COLR"), Content: colr},
		ot.Table{Tag: ot.MustNewTag("CPAL"), Content: cpal},
	)

	reg := NewFontRegistry()
	id, err := reg.RegisterFallbackTTF(colrTTF)
	if err != nil {
		t.Fatal(err)
	}
	if !reg.lookup(id).isColor {
		t.Fatal("expected COLR/CPAL font to be detected as color font")
	}

	bmp, ok := RasterizeGlyph(reg, id, baseGID, 32, 16, 0)
	if !ok || !bmp.IsColor || bmp.Width <= 0 || bmp.Height <= 0 || len(bmp.Pixels) != bmp.Width*bmp.Height*4 {
		t.Fatalf("unexpected COLRv0 bitmap: ok=%t color=%t %dx%d len=%d", ok, bmp.IsColor, bmp.Width, bmp.Height, len(bmp.Pixels))
	}
	var hasRed, hasBlue bool
	for i := 0; i < len(bmp.Pixels); i += 4 {
		r, g, b, a := bmp.Pixels[i], bmp.Pixels[i+1], bmp.Pixels[i+2], bmp.Pixels[i+3]
		if a > 200 && r > 180 && b < 80 {
			hasRed = true
		}
		if a > 200 && b > 180 && r < 80 && g < 160 {
			hasBlue = true
		}
	}
	if !hasRed || !hasBlue {
		t.Fatalf("COLRv0 glyph missing expected layer colors: hasRed=%t hasBlue=%t", hasRed, hasBlue)
	}
}

func TestSystemFallbackMultiScriptAndEmoji(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("checks macOS system fallback fonts")
	}
	reg := NewSystemFontRegistry()
	shaper := NewShaper(reg)
	c := style.S().FontSize(16).Apply(style.DefaultStyle())

	mixed := "Hello こんにちは 你好 안녕하세요 مرحبا שלום Γειά Привет ∑∫√∞≠≤≥→←↑↓"
	line := shaper.ShapeGlyphs(mixed, &c)
	fontSet := make(map[FontID]bool)
	for _, g := range line.Glyphs {
		fontSet[g.FontID] = true
		if g.GlyphID == 0 {
			t.Fatalf("unexpected .notdef in multi-script line (font=%d): %+v", g.FontID, g)
		}
		bmp, ok := RasterizeGlyph(reg, g.FontID, g.GlyphID, 32, 16, 0)
		if !ok {
			t.Fatalf("failed to rasterize glyph %+v", g)
		}
		_ = bmp
	}
	if len(fontSet) < 2 {
		t.Fatalf("expected multiple resolved faces for multi-script text, got %d", len(fontSet))
	}

	emojiLine := shaper.ShapeGlyphs("Launch 🚀 🎨 ✨ 🔥 ✅ 🌍 🎉 🧭", &c)
	colorCount := 0
	for _, g := range emojiLine.Glyphs {
		if g.GlyphID == 0 {
			t.Fatalf("unexpected .notdef in emoji line: %+v", g)
		}
		bmp, ok := RasterizeGlyph(reg, g.FontID, g.GlyphID, 32, 16, 0)
		if !ok {
			t.Fatalf("failed to rasterize emoji glyph %+v", g)
		}
		if bmp.IsColor {
			colorCount++
			t.Logf("color glyph gid=%d font=%d adv=%.2f size=%dx%d bearing=(%.1f,%.1f)",
				g.GlyphID, g.FontID, g.Advance, bmp.Width, bmp.Height, bmp.BearingX, bmp.BearingY)
			if len(bmp.Pixels) != bmp.Width*bmp.Height*4 {
				t.Fatalf("invalid RGBA8 pixel buffer length %d for %dx%d", len(bmp.Pixels), bmp.Width, bmp.Height)
			}
		}
	}
	if colorCount < 8 {
		t.Fatalf("expected all 8 emojis to rasterize as color bitmaps, got %d", colorCount)
	}
}

func TestSplitFallbackSpacesHelper(t *testing.T) {
	srcReg, err := readSingleFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	srcBold, err := readSingleFont(gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	noSpaceSrc, err := readSingleFont(makeMappedTTF(t, goregular.TTF, map[rune]uint16{
		'A': lookupGID(t, goregular.TTF, 'A'),
	}))
	if err != nil {
		t.Fatal(err)
	}

	primaryFace := font.NewFace(srcReg.font)
	fallbackFace := font.NewFace(srcBold.font)
	noSpaceFace := font.NewFace(noSpaceSrc.font)

	if got := splitFallbackSpaces(nil, primaryFace); len(got) != 0 {
		t.Fatalf("empty input returned %d parts", len(got))
	}

	primaryRunes := []rune("Hello world")
	primaryOnly := []shaping.Input{{
		Text:      primaryRunes,
		RunStart:  0,
		RunEnd:    len(primaryRunes),
		Direction: di.DirectionLTR,
		Face:      primaryFace,
		Size:      fixed.I(16),
	}}
	if allocs := testing.AllocsPerRun(20, func() {
		got := splitFallbackSpaces(primaryOnly, primaryFace)
		if len(got) != 1 || &got[0] != &primaryOnly[0] {
			t.Fatalf("primary-only path did not return original slice")
		}
	}); allocs != 0 {
		t.Fatalf("primary-only path allocated %.1f times; want 0", allocs)
	}

	fallbackRunes := []rune("A  🚀   🎨 ")
	fallbackParts := []shaping.Input{
		{
			Text:      fallbackRunes,
			RunStart:  0,
			RunEnd:    3,
			Direction: di.DirectionLTR,
			Face:      primaryFace,
			Size:      fixed.I(32),
			Script:    language.Latin,
			Language:  "en",
		},
		{
			Text:         fallbackRunes,
			RunStart:     3,
			RunEnd:       len(fallbackRunes),
			Direction:    di.DirectionRTL,
			Face:         fallbackFace,
			Size:         fixed.I(32),
			Script:       language.Common,
			Language:     "ar",
			FontFeatures: []shaping.FontFeature{{Tag: ot.MustNewTag("liga"), Value: 1}},
		},
	}

	if got := splitFallbackSpaces(fallbackParts, noSpaceFace); len(got) != len(fallbackParts) || &got[0] != &fallbackParts[0] {
		t.Fatalf("missing primary space glyph should return parts unchanged")
	}

	got := splitFallbackSpaces(fallbackParts, primaryFace)
	want := []struct {
		start, end int
		face       *font.Face
		dir        di.Direction
		script     language.Script
		lang       language.Language
	}{
		{0, 3, primaryFace, di.DirectionLTR, language.Latin, "en"},
		{3, 4, fallbackFace, di.DirectionRTL, language.Common, "ar"},
		{4, 7, primaryFace, di.DirectionRTL, language.Common, "ar"},
		{7, 8, fallbackFace, di.DirectionRTL, language.Common, "ar"},
		{8, 9, primaryFace, di.DirectionRTL, language.Common, "ar"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d parts, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.RunStart != w.start || g.RunEnd != w.end || g.Face != w.face ||
			g.Direction != w.dir || g.Script != w.script || g.Language != w.lang ||
			g.Size != fixed.I(32) || &g.Text[0] != &fallbackRunes[0] {
			t.Fatalf("part[%d] = %+v; want [%d:%d] face=%p dir=%v script=%v lang=%v",
				i, g, w.start, w.end, w.face, w.dir, w.script, w.lang)
		}
		if i > 0 && len(g.FontFeatures) != 1 {
			t.Fatalf("part[%d] lost FontFeatures: %+v", i, g.FontFeatures)
		}
	}
}

func TestFallbackSpacesUsePrimaryFace(t *testing.T) {
	reg := NewFontRegistry()
	primarySpaceGID := lookupGID(t, goregular.TTF, ' ')
	primaryMap := map[rune]uint16{
		' ': primarySpaceGID,
		'A': lookupGID(t, goregular.TTF, 'A'),
		'B': lookupGID(t, goregular.TTF, 'B'),
	}
	wideSpaceGID := lookupGID(t, gobold.TTF, 'W')
	fallbackMap := map[rune]uint16{
		' ': wideSpaceGID,
		'🚀': lookupGID(t, gobold.TTF, 'O'),
		'🎨': lookupGID(t, gobold.TTF, 'X'),
	}

	primaryID, err := reg.RegisterTTF("space-primary", style.FontWeightNormal, false, makeMappedTTF(t, goregular.TTF, primaryMap))
	if err != nil {
		t.Fatal(err)
	}
	fallbackID, err := reg.RegisterFallbackTTF(makeMappedTTF(t, gobold.TTF, fallbackMap))
	if err != nil {
		t.Fatal(err)
	}

	shaper := NewShaper(reg)
	c := style.S().FontFamily("space-primary").FontSize(32).Apply(style.DefaultStyle())
	ro := render.NewText(nil, nil)
	ro.SetComputed(&c)

	primarySpaceLine := shaper.ShapeGlyphs(" ", &c)
	if len(primarySpaceLine.Glyphs) != 1 || primarySpaceLine.Glyphs[0].FontID != primaryID {
		t.Fatalf("unexpected primary space glyph: %+v", primarySpaceLine.Glyphs)
	}
	primarySpaceAdv := primarySpaceLine.Glyphs[0].Advance
	if primarySpaceAdv <= 0 || primarySpaceAdv >= 16 {
		t.Fatalf("unexpected primary space advance at 32px: %g", primarySpaceAdv)
	}

	for _, tc := range []struct {
		name      string
		text      string
		wantFonts []FontID
		spaceIdx  []int
	}{
		{
			name:      "mixed_primary_and_fallback",
			text:      "A 🚀 🎨 B",
			wantFonts: []FontID{primaryID, primaryID, fallbackID, primaryID, fallbackID, primaryID, primaryID},
			spaceIdx:  []int{1, 3, 5},
		},
		{
			name:      "fallback_only_with_space",
			text:      "🚀 🎨",
			wantFonts: []FontID{fallbackID, primaryID, fallbackID},
			spaceIdx:  []int{1},
		},
		{
			name:      "contiguous_spaces_between_fallback",
			text:      "A 🚀   🎨 B",
			wantFonts: []FontID{primaryID, primaryID, fallbackID, primaryID, primaryID, primaryID, fallbackID, primaryID, primaryID},
			spaceIdx:  []int{1, 3, 4, 5, 7},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := shaper.ShapeGlyphs(tc.text, &c)
			if len(line.Glyphs) != len(tc.wantFonts) {
				t.Fatalf("glyph count = %d, want %d: %+v", len(line.Glyphs), len(tc.wantFonts), line.Glyphs)
			}
			var cumX float32
			for i, g := range line.Glyphs {
				if g.FontID != tc.wantFonts[i] {
					t.Fatalf("glyph[%d] FontID = %d; want %d (glyphs=%+v)", i, g.FontID, tc.wantFonts[i], line.Glyphs)
				}
				if g.X != cumX {
					t.Fatalf("glyph[%d] X = %g; want %g", i, g.X, cumX)
				}
				cumX += g.Advance
			}
			for _, idx := range tc.spaceIdx {
				g := line.Glyphs[idx]
				if g.GlyphID != primarySpaceGID || g.Advance != primarySpaceAdv {
					t.Fatalf("space glyph[%d] = %+v; want gid=%d adv=%g", idx, g, primarySpaceGID, primarySpaceAdv)
				}
			}

			run := shaper.ShapeRun(tc.text, ro)
			var joined strings.Builder
			var totalClusterAdv float32
			for _, cl := range run.Clusters {
				joined.Write(cl.Bytes)
				advPx := float32(cl.Advance) / 64
				totalClusterAdv += advPx
				if string(cl.Bytes) == " " && advPx != primarySpaceAdv {
					t.Fatalf("space cluster advance = %g; want %g", advPx, primarySpaceAdv)
				}
			}
			if joined.String() != tc.text {
				t.Fatalf("clusters reconstructed %q; want %q", joined.String(), tc.text)
			}
			if totalClusterAdv != cumX {
				t.Fatalf("cluster advance sum %g != glyph advance sum %g", totalClusterAdv, cumX)
			}
		})
	}
}

func TestFallbackSpacesRTLAndBiDi(t *testing.T) {
	reg := NewFontRegistry()
	primarySpaceGID := lookupGID(t, goregular.TTF, ' ')
	primaryMap := map[rune]uint16{
		' ': primarySpaceGID,
		'A': lookupGID(t, goregular.TTF, 'A'),
		'B': lookupGID(t, goregular.TTF, 'B'),
	}
	rtlMap := map[rune]uint16{
		' ': lookupGID(t, gobold.TTF, 'W'),
		'א': lookupGID(t, gobold.TTF, 'a'),
		'ב': lookupGID(t, gobold.TTF, 'b'),
		'ג': lookupGID(t, gobold.TTF, 'c'),
	}
	emojiMap := map[rune]uint16{
		' ': lookupGID(t, gomono.TTF, 'W'),
		'🚀': lookupGID(t, gomono.TTF, 'O'),
		'🎨': lookupGID(t, gomono.TTF, 'X'),
	}

	primaryID, err := reg.RegisterTTF("bidi-primary", style.FontWeightNormal, false, makeMappedTTF(t, goregular.TTF, primaryMap))
	if err != nil {
		t.Fatal(err)
	}
	rtlID, err := reg.RegisterFallbackTTF(makeMappedTTF(t, gobold.TTF, rtlMap))
	if err != nil {
		t.Fatal(err)
	}
	emojiID, err := reg.RegisterFallbackTTF(makeMappedTTF(t, gomono.TTF, emojiMap))
	if err != nil {
		t.Fatal(err)
	}

	shaper := NewShaper(reg)
	c := style.S().FontFamily("bidi-primary").FontSize(24).Apply(style.DefaultStyle())
	ro := render.NewText(nil, nil)
	ro.SetComputed(&c)

	primarySpaceAdv := shaper.ShapeGlyphs(" ", &c).Glyphs[0].Advance
	gidA := lookupGID(t, goregular.TTF, 'A')
	gidB := lookupGID(t, goregular.TTF, 'B')
	gidAlef := lookupGID(t, gobold.TTF, 'a')
	gidBet := lookupGID(t, gobold.TTF, 'b')
	gidGimel := lookupGID(t, gobold.TTF, 'c')
	gidRocket := lookupGID(t, gomono.TTF, 'O')
	gidPalette := lookupGID(t, gomono.TTF, 'X')

	type wantGlyph struct {
		fontID FontID
		gid    uint16
		isSp   bool
	}

	for _, tc := range []struct {
		name       string
		text       string
		wantVisual []wantGlyph
	}{
		{
			name: "rtl_with_fallback_spaces",
			text: "אב 🚀 🎨 בג",
			wantVisual: []wantGlyph{
				{rtlID, gidGimel, false},
				{rtlID, gidBet, false},
				{primaryID, primarySpaceGID, true},
				{emojiID, gidPalette, false},
				{primaryID, primarySpaceGID, true},
				{emojiID, gidRocket, false},
				{primaryID, primarySpaceGID, true},
				{rtlID, gidBet, false},
				{rtlID, gidAlef, false},
			},
		},
		{
			name: "rtl_paragraph_with_embedded_ltr_fallback",
			text: "אב A 🚀 B בג",
			wantVisual: []wantGlyph{
				{rtlID, gidGimel, false},
				{rtlID, gidBet, false},
				{primaryID, primarySpaceGID, true},
				{primaryID, gidA, false},
				{primaryID, primarySpaceGID, true},
				{emojiID, gidRocket, false},
				{primaryID, primarySpaceGID, true},
				{primaryID, gidB, false},
				{primaryID, primarySpaceGID, true},
				{rtlID, gidBet, false},
				{rtlID, gidAlef, false},
			},
		},
		{
			name: "ltr_paragraph_with_embedded_rtl_fallback",
			text: "A אב 🚀 בג B",
			wantVisual: []wantGlyph{
				{primaryID, gidA, false},
				{primaryID, primarySpaceGID, true},
				{rtlID, gidGimel, false},
				{rtlID, gidBet, false},
				{primaryID, primarySpaceGID, true},
				{emojiID, gidRocket, false},
				{primaryID, primarySpaceGID, true},
				{rtlID, gidBet, false},
				{rtlID, gidAlef, false},
				{primaryID, primarySpaceGID, true},
				{primaryID, gidB, false},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := shaper.ShapeGlyphs(tc.text, &c)
			if len(line.Glyphs) != len(tc.wantVisual) {
				t.Fatalf("glyph count = %d, want %d: %+v", len(line.Glyphs), len(tc.wantVisual), line.Glyphs)
			}
			var cumX float32
			for i, w := range tc.wantVisual {
				g := line.Glyphs[i]
				if g.FontID != w.fontID || g.GlyphID != w.gid {
					t.Fatalf("visual glyph[%d] = (font=%d, gid=%d); want (font=%d, gid=%d)",
						i, g.FontID, g.GlyphID, w.fontID, w.gid)
				}
				if g.X != cumX {
					t.Fatalf("visual glyph[%d] X = %g; want %g", i, g.X, cumX)
				}
				if w.isSp && g.Advance != primarySpaceAdv {
					t.Fatalf("visual space glyph[%d] Advance = %g; want %g", i, g.Advance, primarySpaceAdv)
				}
				if g.Advance <= 0 {
					t.Fatalf("visual glyph[%d] has non-positive advance %g", i, g.Advance)
				}
				cumX += g.Advance
			}

			run := shaper.ShapeRun(tc.text, ro)
			var joined strings.Builder
			var totalClusterAdv float32
			for i, cl := range run.Clusters {
				joined.Write(cl.Bytes)
				advPx := float32(cl.Advance) / 64
				if advPx <= 0 {
					t.Fatalf("cluster[%d] %q has non-positive advance %g", i, cl.Bytes, advPx)
				}
				if string(cl.Bytes) == " " && advPx != primarySpaceAdv {
					t.Fatalf("space cluster[%d] advance = %g; want %g", i, advPx, primarySpaceAdv)
				}
				totalClusterAdv += advPx
			}
			if joined.String() != tc.text {
				t.Fatalf("clusters reconstructed %q; want %q", joined.String(), tc.text)
			}
			if totalClusterAdv != cumX {
				t.Fatalf("cluster advance sum %g != glyph advance sum %g", totalClusterAdv, cumX)
			}
		})
	}
}

func TestMacOSEmojiSpaceAdvance(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("checks macOS system font and Apple Color Emoji spacing")
	}
	reg := NewSystemFontRegistry()
	shaper := NewShaper(reg)
	c := style.S().FontSize(32).Apply(style.DefaultStyle())

	ref := shaper.ShapeGlyphs("a b", &c)
	if len(ref.Glyphs) != 3 {
		t.Fatalf("reference glyph count = %d; want 3", len(ref.Glyphs))
	}
	primarySpace := ref.Glyphs[1]
	if primarySpace.Advance <= 0 || primarySpace.Advance >= 16 {
		t.Fatalf("unexpected primary space advance at 32px: %g", primarySpace.Advance)
	}

	line := shaper.ShapeGlyphs("Launch 🚀 🎨 inline!", &c)
	if len(line.Glyphs) != 18 {
		t.Fatalf("glyph count = %d; want 18: %+v", len(line.Glyphs), line.Glyphs)
	}
	for _, idx := range []int{6, 8, 10} {
		g := line.Glyphs[idx]
		if g.FontID != primarySpace.FontID {
			t.Fatalf("space glyph[%d] used FontID %d; want primary FontID %d", idx, g.FontID, primarySpace.FontID)
		}
		if g.Advance != primarySpace.Advance || g.Advance >= 16 {
			t.Fatalf("space glyph[%d] Advance = %g; want primary %g (< 16)", idx, g.Advance, primarySpace.Advance)
		}
	}

	emojiOnly := shaper.ShapeGlyphs("🚀 🎨", &c)
	if len(emojiOnly.Glyphs) != 3 {
		t.Fatalf("emoji-only glyph count = %d; want 3: %+v", len(emojiOnly.Glyphs), emojiOnly.Glyphs)
	}
	if emojiOnly.Glyphs[1].FontID != primarySpace.FontID || emojiOnly.Glyphs[1].Advance != primarySpace.Advance {
		t.Fatalf("emoji-only space glyph = %+v; want FontID=%d Advance=%g",
			emojiOnly.Glyphs[1], primarySpace.FontID, primarySpace.Advance)
	}
}

func BenchmarkShapePrimaryFastPath(b *testing.B) {
	reg := NewFontRegistry()
	if _, err := reg.RegisterFallbackTTF(gobold.TTF); err != nil {
		b.Fatal(err)
	}
	shaper := NewShaper(reg)
	c := style.S().FontSize(14).Apply(style.DefaultStyle())
	samples := []string{
		"The quick brown fox jumps over the lazy dog.",
		"Kite renders crisp typography across platforms.",
		"Fast path stays on the primary face without locks.",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := samples[i%len(samples)]
		shaper.mu.Lock()
		clear(shaper.cache)
		shaper.mu.Unlock()
		_ = shaper.ShapeGlyphs(s, &c)
	}
}

func BenchmarkShapeWithFallback(b *testing.B) {
	reg := NewFontRegistry()
	primaryMap := make(map[rune]uint16)
	for r := rune(' '); r <= '~'; r++ {
		if gid, ok := func() (uint16, bool) {
			src, err := readSingleFont(goregular.TTF)
			if err != nil {
				return 0, false
			}
			g, ok := src.font.NominalGlyph(r)
			return uint16(g), ok
		}(); ok {
			primaryMap[r] = gid
		}
	}
	srcBold, err := readSingleFont(gobold.TTF)
	if err != nil {
		b.Fatal(err)
	}
	gidA, _ := srcBold.font.NominalGlyph('A')
	gidB, _ := srcBold.font.NominalGlyph('B')
	fallbackMap := map[rune]uint16{
		'日': uint16(gidA),
		'本': uint16(gidB),
		'語': uint16(gidA),
	}
	loader, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		b.Fatal(err)
	}
	buildTTF := func(base []byte, m map[rune]uint16) []byte {
		ld, err := ot.NewLoader(bytes.NewReader(base))
		if err != nil {
			b.Fatal(err)
		}
		var tbls []ot.Table
		for _, tag := range ld.Tables() {
			if tag == ot.MustNewTag("cmap") {
				continue
			}
			raw, err := ld.RawTable(tag)
			if err != nil {
				b.Fatal(err)
			}
			tbls = append(tbls, ot.Table{Tag: tag, Content: raw})
		}
		tbls = append(tbls, ot.Table{Tag: ot.MustNewTag("cmap"), Content: buildCmapFormat12(m)})
		return ot.WriteTTF(tbls)
	}
	_ = loader
	if _, err := reg.RegisterTTF("bench-primary", style.FontWeightNormal, false, buildTTF(goregular.TTF, primaryMap)); err != nil {
		b.Fatal(err)
	}
	if _, err := reg.RegisterFallbackTTF(buildTTF(gobold.TTF, fallbackMap)); err != nil {
		b.Fatal(err)
	}
	shaper := NewShaper(reg)
	c := style.S().FontFamily("bench-primary").FontSize(14).Apply(style.DefaultStyle())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		shaper.mu.Lock()
		clear(shaper.cache)
		shaper.mu.Unlock()
		_ = shaper.ShapeGlyphs("Hello 日本語 world 日本語!", &c)
	}
}
