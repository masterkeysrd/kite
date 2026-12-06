//go:build linux

package freetype

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

func TestStructLayoutLP64(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("LP64 offset assertions apply only to 64-bit platforms")
	}

	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"sizeof(ftVector)", unsafe.Sizeof(ftVector{}), 16},
		{"offsetof(ftVector.X)", unsafe.Offsetof(ftVector{}.X), 0},
		{"offsetof(ftVector.Y)", unsafe.Offsetof(ftVector{}.Y), 8},
		{"sizeof(ftGeneric)", unsafe.Sizeof(ftGeneric{}), 16},
		{"sizeof(ftBBox)", unsafe.Sizeof(ftBBox{}), 32},
		{"sizeof(ftGlyphMetrics)", unsafe.Sizeof(ftGlyphMetrics{}), 64},

		{"sizeof(ftBitmap)", unsafe.Sizeof(ftBitmap{}), 40},
		{"offsetof(ftBitmap.rows)", unsafe.Offsetof(ftBitmap{}.rows), 0},
		{"offsetof(ftBitmap.width)", unsafe.Offsetof(ftBitmap{}.width), 4},
		{"offsetof(ftBitmap.pitch)", unsafe.Offsetof(ftBitmap{}.pitch), 8},
		{"offsetof(ftBitmap.buffer)", unsafe.Offsetof(ftBitmap{}.buffer), 16},
		{"offsetof(ftBitmap.numGrays)", unsafe.Offsetof(ftBitmap{}.numGrays), 24},
		{"offsetof(ftBitmap.pixelMode)", unsafe.Offsetof(ftBitmap{}.pixelMode), 26},
		{"offsetof(ftBitmap.paletteMode)", unsafe.Offsetof(ftBitmap{}.paletteMode), 27},
		{"offsetof(ftBitmap.palette)", unsafe.Offsetof(ftBitmap{}.palette), 32},

		{"sizeof(ftBitmapSize)", unsafe.Sizeof(ftBitmapSize{}), 32},
		{"offsetof(ftBitmapSize.height)", unsafe.Offsetof(ftBitmapSize{}.height), 0},
		{"offsetof(ftBitmapSize.width)", unsafe.Offsetof(ftBitmapSize{}.width), 2},
		{"offsetof(ftBitmapSize.size)", unsafe.Offsetof(ftBitmapSize{}.size), 8},
		{"offsetof(ftBitmapSize.xPpem)", unsafe.Offsetof(ftBitmapSize{}.xPpem), 16},
		{"offsetof(ftBitmapSize.yPpem)", unsafe.Offsetof(ftBitmapSize{}.yPpem), 24},

		{"sizeof(ftSizeMetrics)", unsafe.Sizeof(ftSizeMetrics{}), 56},
		{"offsetof(ftSizeMetrics.xPpem)", unsafe.Offsetof(ftSizeMetrics{}.xPpem), 0},
		{"offsetof(ftSizeMetrics.yPpem)", unsafe.Offsetof(ftSizeMetrics{}.yPpem), 2},
		{"offsetof(ftSizeRec.metrics)", unsafe.Offsetof(ftSizeRec{}.metrics), 24},

		{"offsetof(ftFaceRec.numFaces)", unsafe.Offsetof(ftFaceRec{}.numFaces), 0},
		{"offsetof(ftFaceRec.faceIndex)", unsafe.Offsetof(ftFaceRec{}.faceIndex), 8},
		{"offsetof(ftFaceRec.faceFlags)", unsafe.Offsetof(ftFaceRec{}.faceFlags), 16},
		{"offsetof(ftFaceRec.numFixedSizes)", unsafe.Offsetof(ftFaceRec{}.numFixedSizes), 56},
		{"offsetof(ftFaceRec.availableSizes)", unsafe.Offsetof(ftFaceRec{}.availableSizes), 64},
		{"offsetof(ftFaceRec.unitsPerEM)", unsafe.Offsetof(ftFaceRec{}.unitsPerEM), 136},
		{"offsetof(ftFaceRec.glyph)", unsafe.Offsetof(ftFaceRec{}.glyph), 152},
		{"offsetof(ftFaceRec.size)", unsafe.Offsetof(ftFaceRec{}.size), 160},

		{"offsetof(ftGlyphSlotRec.format)", unsafe.Offsetof(ftGlyphSlotRec{}.format), 144},
		{"offsetof(ftGlyphSlotRec.bitmap)", unsafe.Offsetof(ftGlyphSlotRec{}.bitmap), 152},
		{"offsetof(ftGlyphSlotRec.bitmapLeft)", unsafe.Offsetof(ftGlyphSlotRec{}.bitmapLeft), 192},
		{"offsetof(ftGlyphSlotRec.bitmapTop)", unsafe.Offsetof(ftGlyphSlotRec{}.bitmapTop), 196},

		{"sizeof(ftVarAxis)", unsafe.Sizeof(ftVarAxis{}), 48},
		{"offsetof(ftVarAxis.name)", unsafe.Offsetof(ftVarAxis{}.name), 0},
		{"offsetof(ftVarAxis.minimum)", unsafe.Offsetof(ftVarAxis{}.minimum), 8},
		{"offsetof(ftVarAxis.def)", unsafe.Offsetof(ftVarAxis{}.def), 16},
		{"offsetof(ftVarAxis.maximum)", unsafe.Offsetof(ftVarAxis{}.maximum), 24},
		{"offsetof(ftVarAxis.tag)", unsafe.Offsetof(ftVarAxis{}.tag), 32},
		{"offsetof(ftVarAxis.strid)", unsafe.Offsetof(ftVarAxis{}.strid), 40},

		{"sizeof(ftMMVar)", unsafe.Sizeof(ftMMVar{}), 32},
		{"offsetof(ftMMVar.numAxis)", unsafe.Offsetof(ftMMVar{}.numAxis), 0},
		{"offsetof(ftMMVar.numDesigns)", unsafe.Offsetof(ftMMVar{}.numDesigns), 4},
		{"offsetof(ftMMVar.numNamedStyles)", unsafe.Offsetof(ftMMVar{}.numNamedStyles), 8},
		{"offsetof(ftMMVar.axis)", unsafe.Offsetof(ftMMVar{}.axis), 16},
		{"offsetof(ftMMVar.namedStyle)", unsafe.Offsetof(ftMMVar{}.namedStyle), 24},
	}

	for _, tc := range checks {
		if tc.got != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestFlagConstants(t *testing.T) {
	if ftLoadRender != 0x4 {
		t.Errorf("ftLoadRender = 0x%x, want 0x4", ftLoadRender)
	}
	if ftLoadTargetLight != 0x10000 {
		t.Errorf("ftLoadTargetLight = 0x%x, want 0x10000", ftLoadTargetLight)
	}
	if ftLoadColor != 0x100000 {
		t.Errorf("ftLoadColor = 0x%x, want 0x100000", ftLoadColor)
	}
	if ftTagWght != 0x77676874 {
		t.Errorf("ftTagWght = 0x%x, want 0x77676874", ftTagWght)
	}
	if ftTagOpsz != 0x6f70737a {
		t.Errorf("ftTagOpsz = 0x%x, want 0x6f70737a", ftTagOpsz)
	}
}

func TestConvertBitmap(t *testing.T) {
	t.Run("gray padded pitch", func(t *testing.T) {
		src := []byte{
			10, 20, 30, 0xAA,
			40, 50, 60, 0xBB,
		}
		pix, isColor, ok := convertBitmap(3, 2, 4, ftPixelModeGray, src)
		if !ok || isColor {
			t.Fatalf("convertBitmap gray: ok=%t isColor=%t", ok, isColor)
		}
		want := []byte{10, 20, 30, 40, 50, 60}
		if !bytes.Equal(pix, want) {
			t.Fatalf("got %v, want %v", pix, want)
		}
	})

	t.Run("gray negative pitch bottom-up", func(t *testing.T) {
		// In FreeType, negative pitch points buffer at bottom row (y = rows-1).
		src := []byte{
			40, 50, 60, 0xFF, // bottom row (y = 1)
			10, 20, 30, 0xFF, // top row (y = 0)
		}
		pix, isColor, ok := convertBitmap(3, 2, -4, ftPixelModeGray, src)
		if !ok || isColor {
			t.Fatalf("convertBitmap gray negative pitch: ok=%t isColor=%t", ok, isColor)
		}
		want := []byte{10, 20, 30, 40, 50, 60}
		if !bytes.Equal(pix, want) {
			t.Fatalf("got %v, want %v", pix, want)
		}
	})

	t.Run("mono 1bpp unpack", func(t *testing.T) {
		// 10 pixels wide -> 2 bytes per row, MSB first.
		// Row 0: 1010_0000 1100_0000 -> 0xA0, 0xC0
		// Row 1: 0100_0000 0100_0000 -> 0x40, 0x40
		src := []byte{0xA0, 0xC0, 0x40, 0x40}
		pix, isColor, ok := convertBitmap(10, 2, 2, ftPixelModeMono, src)
		if !ok || isColor {
			t.Fatalf("convertBitmap mono: ok=%t isColor=%t", ok, isColor)
		}
		want := []byte{
			0xFF, 0x00, 0xFF, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF,
			0x00, 0xFF, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF,
		}
		if !bytes.Equal(pix, want) {
			t.Fatalf("got %v, want %v", pix, want)
		}
	})

	t.Run("bgra to premultiplied rgba with negative pitch", func(t *testing.T) {
		// Two 2x1 rows stored bottom-up (pitch = -8):
		// Bottom row (y=1): [B=1, G=2, R=3, A=4], [B=5, G=6, R=7, A=8]
		// Top row    (y=0): [B=10, G=20, R=30, A=40], [B=50, G=60, R=70, A=80]
		src := []byte{
			1, 2, 3, 4, 5, 6, 7, 8,
			10, 20, 30, 40, 50, 60, 70, 80,
		}
		pix, isColor, ok := convertBitmap(2, 2, -8, ftPixelModeBGRA, src)
		if !ok || !isColor {
			t.Fatalf("convertBitmap bgra: ok=%t isColor=%t", ok, isColor)
		}
		want := []byte{
			30, 20, 10, 40, 70, 60, 50, 80,
			3, 2, 1, 4, 7, 6, 5, 8,
		}
		if !bytes.Equal(pix, want) {
			t.Fatalf("got %v, want %v", pix, want)
		}
	})

	t.Run("unsupported pixel mode and truncated buffer", func(t *testing.T) {
		if _, _, ok := convertBitmap(2, 2, 2, 99, []byte{1, 2, 3, 4}); ok {
			t.Fatal("expected unsupported pixel mode to fail")
		}
		if _, _, ok := convertBitmap(4, 2, 4, ftPixelModeGray, []byte{1, 2, 3}); ok {
			t.Fatal("expected truncated buffer to fail")
		}
	})
}

func TestChooseBestStrikeIndex(t *testing.T) {
	strikes := []ftBitmapSize{
		{height: 32, width: 32, yPpem: 32 * 64},
		{height: 109, width: 136, yPpem: 109 * 64},
		{height: 64, width: 64, yPpem: 64 * 64},
	}

	// Prefers smallest strike >= ppem.
	idx, sp, ok := chooseBestStrikeIndex(strikes, 48)
	if !ok || idx != 2 || sp != 64 {
		t.Fatalf("ppem=48: got idx=%d sp=%g ok=%t, want idx=2 sp=64", idx, sp, ok)
	}

	// Exact match.
	idx, sp, ok = chooseBestStrikeIndex(strikes, 32)
	if !ok || idx != 0 || sp != 32 {
		t.Fatalf("ppem=32: got idx=%d sp=%g ok=%t, want idx=0 sp=32", idx, sp, ok)
	}

	// Falls back to largest available strike when ppem exceeds all strikes.
	idx, sp, ok = chooseBestStrikeIndex(strikes, 160)
	if !ok || idx != 1 || sp != 109 {
		t.Fatalf("ppem=160: got idx=%d sp=%g ok=%t, want idx=1 sp=109", idx, sp, ok)
	}

	// Height fallback when yPpem == 0.
	idx, sp, ok = chooseBestStrikeIndex([]ftBitmapSize{{height: 24}}, 20)
	if !ok || idx != 0 || sp != 24 {
		t.Fatalf("height fallback: got idx=%d sp=%g ok=%t", idx, sp, ok)
	}

	// Empty strikes.
	if _, _, ok := chooseBestStrikeIndex(nil, 16); ok {
		t.Fatal("expected empty strikes to fail")
	}
}

func TestInvalidInputsAndNilReceiver(t *testing.T) {
	if _, err := OpenFile("", 0, 400, false); err == nil {
		t.Fatal("expected error for empty path")
	}
	if _, err := OpenFile("/nonexistent/font.ttf", -1, 400, false); err == nil {
		t.Fatal("expected error for negative face index")
	}
	if _, err := OpenBytes(nil, 0, 400, false); err == nil {
		t.Fatal("expected error for empty data")
	}
	if _, err := OpenBytes([]byte{1, 2, 3}, -1, 400, false); err == nil {
		t.Fatal("expected error for negative face index")
	}

	var nilFace *Face
	nilFace.Close()
	if _, ok := nilFace.Rasterize(1, 16, 16, 0, false); ok {
		t.Fatal("expected nil Face.Rasterize to return false")
	}

	emptyFace := &Face{}
	emptyFace.Close()
	for _, tc := range []struct {
		ppem float32
		subX float32
	}{
		{0, 0},
		{-10, 0},
		{40000, 0},
		{16, -0.1},
		{16, 1.0},
		{16, 0},
	} {
		if _, ok := emptyFace.Rasterize(1, tc.ppem, 16, tc.subX, false); ok {
			t.Fatalf("expected invalid Rasterize(%g, %g) on closed face to return false", tc.ppem, tc.subX)
		}
	}
}

func TestLiveFreeTypeOpenAndRasterize(t *testing.T) {
	if !Available() {
		t.Skip("libfreetype.so.6 unavailable")
	}

	parsed, err := sfnt.Parse(goregular.TTF)
	if err != nil {
		t.Fatalf("sfnt.Parse(goregular.TTF): %v", err)
	}
	var buf sfnt.Buffer
	gidA, err := parsed.GlyphIndex(&buf, 'A')
	if err != nil || gidA == 0 {
		t.Fatalf("GlyphIndex('A'): gid=%d err=%v", gidA, err)
	}
	gidSpace, err := parsed.GlyphIndex(&buf, ' ')
	if err != nil {
		t.Fatalf("GlyphIndex(' '): err=%v", err)
	}

	face, err := OpenBytes(goregular.TTF, 0, 400, false)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	defer face.Close()

	bmp, ok := face.Rasterize(uint16(gidA), 24, 24, 0, false)
	if !ok || bmp.IsColor || bmp.Width <= 0 || bmp.Height <= 0 || len(bmp.Pixels) != bmp.Width*bmp.Height {
		t.Fatalf("Rasterize('A'): ok=%t color=%t %dx%d len=%d", ok, bmp.IsColor, bmp.Width, bmp.Height, len(bmp.Pixels))
	}
	if bmp.BearingY <= 0 {
		t.Fatalf("expected positive BearingY for 'A', got %g", bmp.BearingY)
	}

	// Subpixel shift should succeed cleanly and reset back to 0.
	bmpSub, ok := face.Rasterize(uint16(gidA), 24, 24, 0.5, false)
	if !ok || bmpSub.Width <= 0 || bmpSub.Height <= 0 {
		t.Fatalf("Rasterize('A', subpixel=0.5) failed: ok=%t", ok)
	}

	// Space glyph should succeed with empty bitmap.
	bmpSpace, ok := face.Rasterize(uint16(gidSpace), 24, 24, 0, false)
	if !ok || bmpSpace.Width != 0 || bmpSpace.Height != 0 {
		t.Fatalf("Rasterize(' '): ok=%t %dx%d", ok, bmpSpace.Width, bmpSpace.Height)
	}

	// Invalid glyph ID should return ok=false.
	if _, ok := face.Rasterize(65535, 24, 24, 0, false); ok {
		t.Fatal("expected invalid glyph ID 65535 to fail")
	}

	// OpenFile test using temp TTF file.
	fontPath := filepath.Join(t.TempDir(), "goregular.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	fileFace, err := OpenFile(fontPath, 0, 400, false)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	bmpFile, ok := fileFace.Rasterize(uint16(gidA), 16, 16, 0, false)
	fileFace.Close()
	if !ok || bmpFile.Width <= 0 || bmpFile.Height <= 0 {
		t.Fatalf("OpenFile Rasterize('A'): ok=%t %dx%d", ok, bmpFile.Width, bmpFile.Height)
	}

	// Concurrent OpenBytes / Close should be safe under libMu.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f, err := OpenBytes(goregular.TTF, 0, 400, false)
			if err != nil {
				t.Errorf("concurrent OpenBytes: %v", err)
				return
			}
			_, ok := f.Rasterize(uint16(gidA), 18, 18, 0.25, false)
			if !ok {
				t.Errorf("concurrent Rasterize failed")
			}
			f.Close()
		}()
	}
	wg.Wait()
}

func BenchmarkFreeTypeRasterize(b *testing.B) {
	if !Available() {
		b.Skip("libfreetype.so.6 unavailable")
	}
	parsed, err := sfnt.Parse(goregular.TTF)
	if err != nil {
		b.Fatalf("sfnt.Parse(goregular.TTF): %v", err)
	}
	var buf sfnt.Buffer
	glyphs := make([]uint16, 0, 52)
	for r := 'A'; r <= 'Z'; r++ {
		if gid, err := parsed.GlyphIndex(&buf, r); err == nil && gid != 0 {
			glyphs = append(glyphs, uint16(gid))
		}
	}
	for r := 'a'; r <= 'z'; r++ {
		if gid, err := parsed.GlyphIndex(&buf, r); err == nil && gid != 0 {
			glyphs = append(glyphs, uint16(gid))
		}
	}
	face, err := OpenBytes(goregular.TTF, 0, 400, false)
	if err != nil {
		b.Fatalf("OpenBytes: %v", err)
	}
	defer face.Close()

	// Warm up size & face state.
	face.Rasterize(glyphs[0], 24, 24, 0, false)

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		gid := glyphs[i%len(glyphs)]
		phase := float32(i&3) * 0.25
		if _, ok := face.Rasterize(gid, 24, 24, phase, false); !ok {
			b.Fatalf("Rasterize failed for gid=%d", gid)
		}
	}
}
