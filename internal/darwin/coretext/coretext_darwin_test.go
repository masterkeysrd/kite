//go:build darwin

package coretext

import (
	"bytes"
	"math"
	"os"
	"sync"
	"testing"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/font/gofont/goregular"
)

func glyphIDFromBytes(t *testing.T, data []byte, faceIndex int, r rune) uint16 {
	t.Helper()
	loaders, err := ot.NewLoaders(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ot.NewLoaders: %v", err)
	}
	if faceIndex < 0 || faceIndex >= len(loaders) {
		t.Fatalf("faceIndex %d out of range [0, %d)", faceIndex, len(loaders))
	}
	f, err := font.NewFont(loaders[faceIndex])
	if err != nil {
		t.Fatalf("font.NewFont: %v", err)
	}
	gid, ok := f.NominalGlyph(r)
	if !ok {
		t.Fatalf("missing glyph for %q", r)
	}
	return uint16(gid)
}

func glyphIDFromFile(t *testing.T, path string, faceIndex int, r rune) uint16 {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	loaders, err := ot.NewLoaders(f)
	if err != nil {
		t.Fatalf("ot.NewLoaders(%s): %v", path, err)
	}
	if faceIndex < 0 || faceIndex >= len(loaders) {
		t.Fatalf("%s faceIndex %d out of range [0, %d)", path, faceIndex, len(loaders))
	}
	parsed, err := font.NewFont(loaders[faceIndex])
	if err != nil {
		t.Fatalf("font.NewFont(%s): %v", path, err)
	}
	gid, ok := parsed.NominalGlyph(r)
	if !ok {
		t.Fatalf("%s missing glyph for %q", path, r)
	}
	return uint16(gid)
}

func alphaStats(b Bitmap) (mass float64, centerX, centerY float64, minRow, maxRow int) {
	minRow = b.Height
	maxRow = -1
	for row := range b.Height {
		for col := range b.Width {
			a := float64(b.Pixels[row*b.Width+col])
			if a == 0 {
				continue
			}
			mass += a
			centerX += a * (float64(b.BearingX) + float64(col) + 0.5)
			centerY += a * (float64(row) + 0.5)
			if row < minRow {
				minRow = row
			}
			if row > maxRow {
				maxRow = row
			}
		}
	}
	if mass > 0 {
		centerX /= mass
		centerY /= mass
	}
	return mass, centerX, centerY, minRow, maxRow
}

func TestOpenBytesGoRegularOrientationAndSubpixel(t *testing.T) {
	face, err := OpenBytes(goregular.TTF, 0, 400, false)
	if err != nil {
		t.Fatalf("OpenBytes(goregular): %v", err)
	}
	defer face.Close()

	const ppem = 24.0

	// Space glyph must succeed with an empty bitmap.
	spaceGID := glyphIDFromBytes(t, goregular.TTF, 0, ' ')
	spaceBmp, ok := face.Rasterize(spaceGID, ppem, ppem, 0, false)
	if !ok {
		t.Fatal("Rasterize(' ') returned ok=false")
	}
	if spaceBmp.Width != 0 || spaceBmp.Height != 0 || len(spaceBmp.Pixels) != 0 {
		t.Fatalf("expected empty space bitmap, got %dx%d (%d bytes)", spaceBmp.Width, spaceBmp.Height, len(spaceBmp.Pixels))
	}

	// Visible glyphs: 'H', '_', '\'', 'p'.
	for _, r := range []rune{'H', '_', '\'', 'p'} {
		gid := glyphIDFromBytes(t, goregular.TTF, 0, r)
		bmp, ok := face.Rasterize(gid, ppem, ppem, 0, false)
		if !ok {
			t.Fatalf("Rasterize(%q) failed", r)
		}
		if bmp.IsColor {
			t.Fatalf("Rasterize(%q) unexpectedly returned IsColor=true", r)
		}
		if bmp.Width <= 0 || bmp.Height <= 0 || len(bmp.Pixels) != bmp.Width*bmp.Height {
			t.Fatalf("Rasterize(%q) invalid bitmap %dx%d len=%d", r, bmp.Width, bmp.Height, len(bmp.Pixels))
		}
		mass, _, avgRow, _, _ := alphaStats(bmp)
		if mass == 0 {
			t.Fatalf("Rasterize(%q) produced zero ink", r)
		}
		t.Logf("%q: %dx%d bearing=(%.1f, %.1f) mass=%.0f avgRow=%.2f",
			r, bmp.Width, bmp.Height, bmp.BearingX, bmp.BearingY, mass, avgRow)
	}

	// Verify underscore '_' sits below the baseline (near bottom of padded bitmap, and extends below baseline).
	underBmp, _ := face.Rasterize(glyphIDFromBytes(t, goregular.TTF, 0, '_'), ppem, ppem, 0, false)
	// For '_', the baseline is near or above the ink; with 2px top padding, BearingY <= 4 and Height - BearingY > 2.
	// Wait: let's check both relative to bitmap height and relative to baseline!
	// Inside the bitmap, the glyph's own ink is centered vertically because the bitmap tightly wraps the glyph's bbox + 2px padding on both sides.
	// However, relative to the baseline (row = BearingY):
	// - For '_', ink rows must be BELOW or AT the baseline (row >= int(BearingY) - 1) and height - BearingY > 0.
	// - For '\'', ink rows must be well ABOVE the baseline (all ink rows < BearingY - ppem*0.25).
	// - For 'p', ink must exist both above baseline (row < BearingY) and below baseline (row >= BearingY).
	_, _, underAvgRow, _, underMaxRow := alphaStats(underBmp)
	if underAvgRow < float64(underBmp.BearingY) {
		t.Errorf("'_' avgRow=%.2f expected below baseline BearingY=%.1f (maxRow=%d)", underAvgRow, underBmp.BearingY, underMaxRow)
	}
	if float32(underBmp.Height)-underBmp.BearingY <= 2 {
		t.Errorf("'_' expected to extend below baseline: height=%d bearingY=%.1f", underBmp.Height, underBmp.BearingY)
	}

	// Verify top-to-bottom orientation on asymmetric glyphs:
	// 'A' is wider at the bottom than the top; 'V' is wider at the top than the bottom.
	halfMass := func(r rune) (topMass, botMass float64) {
		b, ok := face.Rasterize(glyphIDFromBytes(t, goregular.TTF, 0, r), ppem, ppem, 0, false)
		if !ok {
			t.Fatalf("Rasterize(%q) failed", r)
		}
		_, _, _, minR, maxR := alphaStats(b)
		mid := float64(minR+maxR) / 2.0
		for row := minR; row <= maxR; row++ {
			for col := range b.Width {
				a := float64(b.Pixels[row*b.Width+col])
				if float64(row) < mid {
					topMass += a
				} else if float64(row) > mid {
					botMass += a
				}
			}
		}
		return topMass, botMass
	}
	aTop, aBot := halfMass('A')
	if aBot <= aTop {
		t.Errorf("'A' expected heavier bottom half than top half (top=%.0f, bottom=%.0f)", aTop, aBot)
	}
	vTop, vBot := halfMass('V')
	if vTop <= vBot {
		t.Errorf("'V' expected heavier top half than bottom half (top=%.0f, bottom=%.0f)", vTop, vBot)
	}

	// For '\'', all ink must sit well above the baseline.
	quoteBmp, _ := face.Rasterize(glyphIDFromBytes(t, goregular.TTF, 0, '\''), ppem, ppem, 0, false)
	_, _, quoteAvgRow, quoteMinRow, quoteMaxRow := alphaStats(quoteBmp)
	if quoteAvgRow >= float64(quoteBmp.BearingY) || float64(quoteBmp.BearingY)-float64(quoteMaxRow) < ppem*0.25 {
		t.Errorf("'\\'' expected well above baseline: bearingY=%.1f minRow=%d maxRow=%d avgRow=%.2f",
			quoteBmp.BearingY, quoteMinRow, quoteMaxRow, quoteAvgRow)
	}

	// For 'p', verify ink spans both above and below baseline.
	pBmp, _ := face.Rasterize(glyphIDFromBytes(t, goregular.TTF, 0, 'p'), ppem, ppem, 0, false)
	var aboveBaseline, belowBaseline bool
	for row := range pBmp.Height {
		for col := range pBmp.Width {
			if pBmp.Pixels[row*pBmp.Width+col] == 0 {
				continue
			}
			if float32(row) < pBmp.BearingY {
				aboveBaseline = true
			}
			if float32(row) >= pBmp.BearingY {
				belowBaseline = true
			}
		}
	}
	if !aboveBaseline || !belowBaseline {
		t.Errorf("'p' must have ink both above and below baseline (above=%v, below=%v, bearingY=%.1f, height=%d)",
			aboveBaseline, belowBaseline, pBmp.BearingY, pBmp.Height)
	}

	// Subpixel X shift verification on 'H'.
	hGID := glyphIDFromBytes(t, goregular.TTF, 0, 'H')
	baseBmp, ok := face.Rasterize(hGID, 18, 18, 0, false)
	if !ok {
		t.Fatal("Rasterize('H') failed")
	}
	_, baseCenterX, _, _, _ := alphaStats(baseBmp)
	for _, phase := range []float32{0.25, 0.5, 0.75} {
		shifted, ok := face.Rasterize(hGID, 18, 18, phase, false)
		if !ok {
			t.Fatalf("Rasterize('H', phase=%g) failed", phase)
		}
		_, shiftedCenterX, _, _, _ := alphaStats(shifted)
		delta := shiftedCenterX - baseCenterX
		if math.Abs(delta-float64(phase)) > 0.15 {
			t.Errorf("subpixelX=%g shifted centerX by %.3f (want ~%.3f)", phase, delta, phase)
		}
	}
}

func TestOpenFileSystemFonts(t *testing.T) {
	t.Run("SFNSVariableWeightsAndOpticalSize", func(t *testing.T) {
		const path = "/System/Library/Fonts/SFNS.ttf"
		if _, err := os.Stat(path); err != nil {
			t.Skipf("%s not available: %v", path, err)
		}
		gid := glyphIDFromFile(t, path, 0, 'H')

		light, err := OpenFile(path, 0, 300, false)
		if err != nil {
			t.Fatalf("OpenFile SFNS weight 300: %v", err)
		}
		defer light.Close()
		if !light.hasWght {
			t.Fatal("expected SFNS.ttf to expose 'wght' variation axis")
		}

		bold, err := OpenFile(path, 0, 700, false)
		if err != nil {
			t.Fatalf("OpenFile SFNS weight 700: %v", err)
		}
		defer bold.Close()

		bmpLight, ok := light.Rasterize(gid, 24, 24, 0, false)
		if !ok {
			t.Fatal("light.Rasterize('H') failed")
		}
		bmpBold, ok := bold.Rasterize(gid, 24, 24, 0, false)
		if !ok {
			t.Fatal("bold.Rasterize('H') failed")
		}
		massLight, _, _, _, _ := alphaStats(bmpLight)
		massBold, _, _, _, _ := alphaStats(bmpBold)
		t.Logf("SFNS 'H' 24px: weight=300 mass=%.0f, weight=700 mass=%.0f", massLight, massBold)
		if massBold <= massLight*1.25 {
			t.Fatalf("expected weight 700 mass (%.0f) > 1.25 * weight 300 mass (%.0f)", massBold, massLight)
		}

		// Exercise optical size changes on the same Face (cache hit/miss).
		bmpSmallOpsz, ok := light.Rasterize(gid, 24, 12, 0, false)
		if !ok || len(bmpSmallOpsz.Pixels) == 0 {
			t.Fatal("light.Rasterize with opsz=12 failed")
		}
		bmpLargeOpsz, ok := light.Rasterize(gid, 24, 72, 0, false)
		if !ok || len(bmpLargeOpsz.Pixels) == 0 {
			t.Fatal("light.Rasterize with opsz=72 failed")
		}
	})

	t.Run("SFNSItalic", func(t *testing.T) {
		const path = "/System/Library/Fonts/SFNSItalic.ttf"
		if _, err := os.Stat(path); err != nil {
			t.Skipf("%s not available: %v", path, err)
		}
		gid := glyphIDFromFile(t, path, 0, 'f')
		face, err := OpenFile(path, 0, 400, true)
		if err != nil {
			t.Fatalf("OpenFile(%s): %v", path, err)
		}
		defer face.Close()

		bmp, ok := face.Rasterize(gid, 20, 20, 0, false)
		if !ok || bmp.Width <= 0 || bmp.Height <= 0 {
			t.Fatalf("SFNSItalic Rasterize('f') failed: ok=%v %dx%d", ok, bmp.Width, bmp.Height)
		}
		mass, _, _, _, _ := alphaStats(bmp)
		if mass == 0 {
			t.Fatal("SFNSItalic 'f' produced zero ink")
		}
	})

	t.Run("MenloTTCIndices", func(t *testing.T) {
		const path = "/System/Library/Fonts/Menlo.ttc"
		if _, err := os.Stat(path); err != nil {
			t.Skipf("%s not available: %v", path, err)
		}
		gid0 := glyphIDFromFile(t, path, 0, 'H')
		gid1 := glyphIDFromFile(t, path, 1, 'H')

		face0, err := OpenFile(path, 0, 0, false)
		if err != nil {
			t.Fatalf("OpenFile(Menlo, 0): %v", err)
		}
		defer face0.Close()

		face1, err := OpenFile(path, 1, 0, false)
		if err != nil {
			t.Fatalf("OpenFile(Menlo, 1): %v", err)
		}
		defer face1.Close()

		bmp0, ok := face0.Rasterize(gid0, 20, 20, 0, false)
		if !ok {
			t.Fatal("Menlo[0] Rasterize('H') failed")
		}
		bmp1, ok := face1.Rasterize(gid1, 20, 20, 0, false)
		if !ok {
			t.Fatal("Menlo[1] Rasterize('H') failed")
		}
		mass0, _, _, _, _ := alphaStats(bmp0)
		mass1, _, _, _, _ := alphaStats(bmp1)
		t.Logf("Menlo 'H' 20px: face[0] mass=%.0f, face[1] mass=%.0f", mass0, mass1)
		if mass1 <= mass0*1.15 {
			t.Fatalf("expected Menlo face 1 (Bold) mass (%.0f) > 1.15 * face 0 (Regular) mass (%.0f)", mass1, mass0)
		}
	})

	t.Run("AppleColorEmojiTTC", func(t *testing.T) {
		const path = "/System/Library/Fonts/Apple Color Emoji.ttc"
		if _, err := os.Stat(path); err != nil {
			t.Skipf("%s not available: %v", path, err)
		}
		gid := glyphIDFromFile(t, path, 0, '❤')
		face, err := OpenFile(path, 0, 0, false)
		if err != nil {
			t.Fatalf("OpenFile(Emoji): %v", err)
		}
		defer face.Close()

		bmp, ok := face.Rasterize(gid, 32, 32, 0, true)
		if !ok {
			t.Fatal("Emoji Rasterize failed")
		}
		if !bmp.IsColor {
			t.Fatal("expected IsColor=true")
		}
		if bmp.Width <= 0 || bmp.Height <= 0 || len(bmp.Pixels) != bmp.Width*bmp.Height*4 {
			t.Fatalf("invalid color bitmap %dx%d len=%d", bmp.Width, bmp.Height, len(bmp.Pixels))
		}
		var sumR, sumG, sumB, sumA uint64
		for i := 0; i < len(bmp.Pixels); i += 4 {
			r := bmp.Pixels[i]
			g := bmp.Pixels[i+1]
			b := bmp.Pixels[i+2]
			a := bmp.Pixels[i+3]
			if r > a || g > a || b > a {
				t.Fatalf("non-premultiplied RGBA pixel at %d: (%d,%d,%d,%d)", i/4, r, g, b, a)
			}
			sumR += uint64(r)
			sumG += uint64(g)
			sumB += uint64(b)
			sumA += uint64(a)
		}
		t.Logf("Emoji heart 32px: %dx%d sumRGBA=(%d,%d,%d,%d)", bmp.Width, bmp.Height, sumR, sumG, sumB, sumA)
		if sumA == 0 || sumR == 0 {
			t.Fatalf("expected non-zero color pixels, got sumRGBA=(%d,%d,%d,%d)", sumR, sumG, sumB, sumA)
		}
		if sumR <= sumG || sumR <= sumB {
			t.Fatalf("expected red channel to dominate for heart emoji (RGBA=%d,%d,%d,%d)", sumR, sumG, sumB, sumA)
		}
	})
}

func TestErrorsLifecycleAndConcurrency(t *testing.T) {
	if _, err := OpenFile("", 0, 400, false); err == nil {
		t.Fatal("expected error for empty path")
	}
	if _, err := OpenFile("/nonexistent/font.ttf", 0, 400, false); err == nil {
		t.Fatal("expected error for nonexistent file")
	}
	if _, err := OpenBytes(nil, 0, 400, false); err == nil {
		t.Fatal("expected error for nil bytes")
	}
	if _, err := OpenBytes(goregular.TTF, -1, 400, false); err == nil {
		t.Fatal("expected error for negative faceIndex")
	}
	if _, err := OpenBytes(goregular.TTF, 99, 400, false); err == nil {
		t.Fatal("expected error for out-of-range faceIndex")
	}

	var nilFace *Face
	nilFace.Close()
	if _, ok := nilFace.Rasterize(1, 16, 16, 0, false); ok {
		t.Fatal("expected nil Face.Rasterize to return false")
	}

	face, err := OpenBytes(goregular.TTF, 0, 400, false)
	if err != nil {
		t.Fatal(err)
	}
	gid := glyphIDFromBytes(t, goregular.TTF, 0, 'A')

	if _, ok := face.Rasterize(gid, 0, 0, 0, false); ok {
		t.Fatal("expected ppem=0 to return false")
	}
	if _, ok := face.Rasterize(gid, 16, 16, float32(math.NaN()), false); ok {
		t.Fatal("expected NaN subpixelX to return false")
	}
	if _, ok := face.Rasterize(65535, 16, 16, 0, false); ok {
		t.Fatal("expected out-of-range glyphID to return false")
	}

	// Concurrent rasterization across goroutines.
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 20 {
				ppem := float32(12 + (i+id)%6)
				bmp, ok := face.Rasterize(gid, ppem, ppem, 0.25, false)
				if !ok || bmp.Width == 0 {
					t.Errorf("concurrent Rasterize failed: ok=%v", ok)
					return
				}
			}
		}(g)
	}
	wg.Wait()

	face.Close()
	face.Close() // idempotent
	if _, ok := face.Rasterize(gid, 16, 16, 0, false); ok {
		t.Fatal("expected Rasterize after Close to return false")
	}
}

func BenchmarkCoreTextRasterize(b *testing.B) {
	face, err := OpenBytes(goregular.TTF, 0, 400, false)
	if err != nil {
		b.Fatal(err)
	}
	defer face.Close()

	loaders, err := ot.NewLoaders(bytes.NewReader(goregular.TTF))
	if err != nil {
		b.Fatal(err)
	}
	parsed, err := font.NewFont(loaders[0])
	if err != nil {
		b.Fatal(err)
	}
	var gids [26]uint16
	for i := range 26 {
		gid, ok := parsed.NominalGlyph(rune('A' + i))
		if !ok {
			b.Fatalf("missing glyph %c", 'A'+i)
		}
		gids[i] = uint16(gid)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bmp, ok := face.Rasterize(gids[i%len(gids)], 16, 16, 0.25, false)
		if !ok || bmp.Width == 0 {
			b.Fatal("rasterize failed")
		}
	}
}
