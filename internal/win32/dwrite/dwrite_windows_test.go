//go:build windows

package dwrite

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/sys/windows"
)

func TestABIStructLayouts(t *testing.T) {
	ptrSize := unsafe.Sizeof(uintptr(0))
	if ptrSize != 8 {
		t.Skipf("64-bit Windows ABI layout test skipped on %d-byte pointer arch", ptrSize)
	}

	if got, want := unsafe.Sizeof(guid{}), uintptr(16); got != want {
		t.Fatalf("sizeof(guid) = %d, want %d", got, want)
	}
	if got, want := unsafe.Sizeof(winRect{}), uintptr(16); got != want {
		t.Fatalf("sizeof(winRect) = %d, want %d", got, want)
	}
	if got, want := unsafe.Sizeof(dwriteGlyphOffset{}), uintptr(8); got != want {
		t.Fatalf("sizeof(dwriteGlyphOffset) = %d, want %d", got, want)
	}
	if got, want := unsafe.Sizeof(dwriteGlyphRun{}), uintptr(48); got != want {
		t.Fatalf("sizeof(dwriteGlyphRun) = %d, want %d", got, want)
	}
	if got, want := unsafe.Offsetof(dwriteGlyphRun{}.fontEmSize), uintptr(8); got != want {
		t.Fatalf("offsetof(dwriteGlyphRun.fontEmSize) = %d, want %d", got, want)
	}
	if got, want := unsafe.Offsetof(dwriteGlyphRun{}.glyphCount), uintptr(12); got != want {
		t.Fatalf("offsetof(dwriteGlyphRun.glyphCount) = %d, want %d", got, want)
	}
	if got, want := unsafe.Offsetof(dwriteGlyphRun{}.glyphIndices), uintptr(16); got != want {
		t.Fatalf("offsetof(dwriteGlyphRun.glyphIndices) = %d, want %d", got, want)
	}
	if got, want := unsafe.Offsetof(dwriteGlyphRun{}.isSideways), uintptr(40); got != want {
		t.Fatalf("offsetof(dwriteGlyphRun.isSideways) = %d, want %d", got, want)
	}
	if got, want := unsafe.Offsetof(dwriteGlyphRun{}.bidiLevel), uintptr(44); got != want {
		t.Fatalf("offsetof(dwriteGlyphRun.bidiLevel) = %d, want %d", got, want)
	}
	if got, want := unsafe.Sizeof(dwriteMatrix{}), uintptr(24); got != want {
		t.Fatalf("sizeof(dwriteMatrix) = %d, want %d", got, want)
	}
	if got, want := unsafe.Sizeof(dwriteFontAxisValue{}), uintptr(8); got != want {
		t.Fatalf("sizeof(dwriteFontAxisValue) = %d, want %d", got, want)
	}
	if got, want := unsafe.Sizeof(dwriteFontAxisRange{}), uintptr(12); got != want {
		t.Fatalf("sizeof(dwriteFontAxisRange) = %d, want %d", got, want)
	}

	// Verify COM vtable slot counts match dwrite.h / dwrite_3.h.
	vtblChecks := []struct {
		name  string
		size  uintptr
		slots uintptr
	}{
		{"iUnknownVTable", unsafe.Sizeof(iUnknownVTable{}), 3},
		{"iDWriteFactoryVTable", unsafe.Sizeof(iDWriteFactoryVTable{}), 24},
		{"iDWriteFactory5VTable", unsafe.Sizeof(iDWriteFactory5VTable{}), 48},
		{"iDWriteFontFileVTable", unsafe.Sizeof(iDWriteFontFileVTable{}), 6},
		{"iDWriteInMemoryFontFileLoaderVTable", unsafe.Sizeof(iDWriteInMemoryFontFileLoaderVTable{}), 6},
		{"iDWriteGlyphRunAnalysisVTable", unsafe.Sizeof(iDWriteGlyphRunAnalysisVTable{}), 6},
		{"iDWriteFontFaceVTable", unsafe.Sizeof(iDWriteFontFaceVTable{}), 18},
		{"iDWriteFontFace5VTable", unsafe.Sizeof(iDWriteFontFace5VTable{}), 58},
		{"iDWriteFontResourceVTable", unsafe.Sizeof(iDWriteFontResourceVTable{}), 15},
	}
	for _, tc := range vtblChecks {
		if got, want := tc.size, tc.slots*ptrSize; got != want {
			t.Errorf("sizeof(%s) = %d (%d slots), want %d (%d slots)",
				tc.name, got, got/ptrSize, want, tc.slots)
		}
	}
}

func TestBearingsFromRect(t *testing.T) {
	tests := []struct {
		name  string
		rect  winRect
		wantX float32
		wantY float32
	}{
		{
			name:  "standard glyph above baseline",
			rect:  winRect{left: 1, top: -11, right: 10, bottom: 2},
			wantX: 1,
			wantY: 11,
		},
		{
			name:  "negative left overhang",
			rect:  winRect{left: -2, top: -14, right: 8, bottom: 0},
			wantX: -2,
			wantY: 14,
		},
		{
			name:  "descender-only punctuation below baseline",
			rect:  winRect{left: 0, top: 2, right: 4, bottom: 6},
			wantX: 0,
			wantY: -2,
		},
		{
			name:  "empty rect",
			rect:  winRect{},
			wantX: 0,
			wantY: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotX, gotY := bearingsFromRect(tc.rect)
			if gotX != tc.wantX || gotY != tc.wantY {
				t.Fatalf("bearingsFromRect(%+v) = (%v, %v), want (%v, %v)",
					tc.rect, gotX, gotY, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestClearTypeRGBToR8(t *testing.T) {
	tests := []struct {
		name   string
		width  int
		height int
		rgb    []byte
		want   []byte
	}{
		{
			name:   "uniform black and white",
			width:  2,
			height: 1,
			rgb:    []byte{0, 0, 0, 255, 255, 255},
			want:   []byte{0, 255},
		},
		{
			name:   "clearType subpixel rounding",
			width:  2,
			height: 2,
			rgb: []byte{
				0, 1, 0, // (0+1+0+1)/3 = 0
				1, 1, 0, // (1+1+0+1)/3 = 1
				10, 20, 30, // (10+20+30+1)/3 = 20
				254, 255, 255, // (254+255+255+1)/3 = 255
			},
			want: []byte{0, 1, 20, 255},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := clearTypeRGBToR8(tc.rgb, tc.width, tc.height)
			if len(got) != len(tc.want) {
				t.Fatalf("len(got) = %d, want %d", len(got), len(tc.want))
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("pixel[%d] = %d, want %d", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestClampAxisAndTags(t *testing.T) {
	if got := clampAxis(50, 100, 900); got != 100 {
		t.Fatalf("clampAxis low = %v, want 100", got)
	}
	if got := clampAxis(1200, 100, 900); got != 900 {
		t.Fatalf("clampAxis high = %v, want 900", got)
	}
	if got := clampAxis(600, 100, 900); got != 600 {
		t.Fatalf("clampAxis mid = %v, want 600", got)
	}

	makeTag := func(s string) uint32 {
		return uint32(s[0]) | uint32(s[1])<<8 | uint32(s[2])<<16 | uint32(s[3])<<24
	}
	if dwriteFontAxisTagWeight != makeTag("wght") {
		t.Fatalf("weight tag = 0x%08x, want 0x%08x", dwriteFontAxisTagWeight, makeTag("wght"))
	}
	if dwriteFontAxisTagOpticalSize != makeTag("opsz") {
		t.Fatalf("opsz tag = 0x%08x, want 0x%08x", dwriteFontAxisTagOpticalSize, makeTag("opsz"))
	}
	if dwriteFontAxisTagItalic != makeTag("ital") {
		t.Fatalf("ital tag = 0x%08x, want 0x%08x", dwriteFontAxisTagItalic, makeTag("ital"))
	}
}

func glyphIndexForCodepoint(t *testing.T, face *Face, cp rune) uint16 {
	t.Helper()
	codepoint := uint32(cp)
	var glyphID uint16
	r1, _, _ := syscall.SyscallN(face.baseFace.vtbl.GetGlyphIndices,
		uintptr(unsafe.Pointer(face.baseFace)),
		uintptr(unsafe.Pointer(&codepoint)),
		1,
		uintptr(unsafe.Pointer(&glyphID)))
	runtime.KeepAlive(codepoint)
	if err := hrError("IDWriteFontFace::GetGlyphIndices", hresult(uint32(r1))); err != nil {
		t.Fatalf("GetGlyphIndices(%q): %v", cp, err)
	}
	return glyphID
}

func TestRuntimeOpenBytesAndRasterize(t *testing.T) {
	face, err := OpenBytes(goregular.TTF, 0, 400, false)
	if err != nil {
		t.Fatalf("OpenBytes(goregular.TTF): %v", err)
	}
	defer face.Close()

	// Color glyphs must immediately delegate back to caller's color rasterizer.
	if bmp, ok := face.Rasterize(1, 16, 16, 0, true); ok || bmp.Width != 0 || len(bmp.Pixels) != 0 {
		t.Fatalf("Rasterize(isColor=true) = (%+v, %v), want (zero, false)", bmp, ok)
	}

	gidA := glyphIndexForCodepoint(t, face, 'A')
	if gidA == 0 {
		t.Fatal("glyphIndex('A') = 0, want non-zero")
	}

	bmp, ok := face.Rasterize(gidA, 16, 16, 0, false)
	if !ok {
		t.Fatal("Rasterize('A') returned false")
	}
	if bmp.Width <= 0 || bmp.Height <= 0 {
		t.Fatalf("Rasterize('A') invalid dimensions %dx%d", bmp.Width, bmp.Height)
	}
	if len(bmp.Pixels) != bmp.Width*bmp.Height {
		t.Fatalf("len(Pixels) = %d, want %d", len(bmp.Pixels), bmp.Width*bmp.Height)
	}
	if bmp.BearingY <= 0 {
		t.Fatalf("BearingY = %v, want > 0 for 'A'", bmp.BearingY)
	}
	nonZero := false
	for _, p := range bmp.Pixels {
		if p > 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		t.Fatal("Rasterize('A') produced all-zero pixels")
	}

	// Subpixel phase offset should also succeed cleanly.
	bmpSub, ok := face.Rasterize(gidA, 16, 16, 0.5, false)
	if !ok || bmpSub.Width <= 0 || bmpSub.Height <= 0 {
		t.Fatalf("Rasterize('A', subpixelX=0.5) = (%dx%d, %v)", bmpSub.Width, bmpSub.Height, ok)
	}

	// Whitespace glyph returns empty bitmap with ok == true.
	gidSpace := glyphIndexForCodepoint(t, face, ' ')
	bmpSpace, ok := face.Rasterize(gidSpace, 16, 16, 0, false)
	if !ok || bmpSpace.Width != 0 || bmpSpace.Height != 0 {
		t.Fatalf("Rasterize(' ') = (%+v, %v), want (empty, true)", bmpSpace, ok)
	}

	// Close must be idempotent and subsequent Rasterize must return false.
	face.Close()
	face.Close()
	if _, ok := face.Rasterize(gidA, 16, 16, 0, false); ok {
		t.Fatal("Rasterize after Close returned true, want false")
	}
}

func TestRuntimeOpenFileSystemFont(t *testing.T) {
	winDir, err := windows.GetWindowsDirectory()
	if err != nil {
		t.Skipf("GetWindowsDirectory failed: %v", err)
	}
	var fontPath string
	for _, name := range []string{"segoeui.ttf", "arial.ttf", "consola.ttf", "tahoma.ttf"} {
		candidate := filepath.Join(winDir, "Fonts", name)
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			fontPath = candidate
			break
		}
	}
	if fontPath == "" {
		t.Skip("no standard system font found in Windows\\Fonts")
	}

	face, err := OpenFile(fontPath, 0, 600, false)
	if err != nil {
		t.Fatalf("OpenFile(%q): %v", fontPath, err)
	}
	defer face.Close()

	gid := glyphIndexForCodepoint(t, face, 'H')
	bmp, ok := face.Rasterize(gid, 20, 20, 0.25, false)
	if !ok || bmp.Width <= 0 || bmp.Height <= 0 || len(bmp.Pixels) != bmp.Width*bmp.Height {
		t.Fatalf("Rasterize('H') from %q failed: (%+v, %v)", fontPath, bmp, ok)
	}
}
