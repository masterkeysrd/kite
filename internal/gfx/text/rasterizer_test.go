package text

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/masterkeysrd/kite/gfx/style"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func withGoRasterizer(t *testing.T) {
	t.Helper()
	SetRasterizer(RasterizerGo)
	t.Cleanup(func() { SetRasterizer(RasterizerAuto) })
}

// closeNativeFaces releases the OS font handles of every record in r.
func closeNativeFaces(r *FontRegistry) {
	r.mu.RLock()
	records := slices.Clone(r.records)
	r.mu.RUnlock()
	for _, rec := range records {
		rec.rasterMu.Lock()
		if rec.native != nil {
			rec.native.Close()
		}
		rec.rasterMu.Unlock()
	}
}

func TestSmallGoGlyphEdgeCoverage(t *testing.T) {
	withGoRasterizer(t)
	registry := NewFontRegistry()
	builtin, face := registry.ResolveFace("sans-serif", style.FontWeightNormal, false)
	custom, err := registry.RegisterTTF("sans-serif", style.FontWeightNormal, false, goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	if registry.lookup(custom).hintedFont() == nil {
		t.Fatal("expected the custom registration to retain its TrueType hints")
	}
	const logical = 13
	for _, dpr := range []float32{1, 1.5} {
		for _, letter := range "HIln" {
			t.Run(fmt.Sprintf("%c/%gx", letter, dpr), func(t *testing.T) {
				glyph, ok := face.NominalGlyph(letter)
				if !ok {
					t.Fatalf("missing glyph for %q", letter)
				}
				ppem := logical * dpr
				before, okBefore := registry.lookup(custom).rasterizeOutline(uint16(glyph), ppem, logical, 0)
				after, okAfter := RasterizeGlyph(registry, custom, uint16(glyph), ppem, logical, 0)
				embedded, ok := RasterizeGlyph(registry, builtin, uint16(glyph), ppem, logical, 0)
				if !ok || !reflect.DeepEqual(embedded, after) {
					t.Fatal("custom and embedded registrations produced different masks")
				}
				if !okBefore || !okAfter {
					t.Fatal("rasterization failed")
				}
				oldY, oldAlpha := topInkPeak(before)
				newY, newAlpha := topInkPeak(after)
				t.Logf("topmost ink row above baseline / peak alpha: %d/%d -> %d/%d", oldY, oldAlpha, newY, newAlpha)
				if newAlpha < 240 || newAlpha-oldAlpha < 100 || newY > oldY || oldY-newY > 1 {
					t.Fatal("expected a crisp top edge within one row of the unhinted edge")
				}
			})
		}
	}
}

func topInkPeak(bitmap GlyphBitmap) (int, int) {
	for y := range bitmap.Height {
		var peak byte
		for _, alpha := range bitmap.Pixels[y*bitmap.Width : (y+1)*bitmap.Width] {
			peak = max(peak, alpha)
		}
		if peak != 0 {
			return int(bitmap.BearingY) - y, int(peak)
		}
	}
	return 0, 0
}

func TestHintedRasterPhaseAndBearings(t *testing.T) {
	// The hinted path only runs when no native rasterizer draws the glyph;
	// without this the test measured CoreText/FreeType/DirectWrite instead.
	withGoRasterizer(t)
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("sans-serif", style.FontWeightNormal, true)
	glyph, ok := face.NominalGlyph('j')
	if !ok {
		t.Fatal("missing italic j")
	}
	inkCenter := func(phase float32) float64 {
		t.Helper()
		bitmap, ok := RasterizeGlyph(registry, id, uint16(glyph), 19.5, 13, phase)
		if !ok || bitmap.Width < 3 || bitmap.Height < 3 || bitmap.BearingY <= 1 || bitmap.BearingX >= 0 {
			t.Fatalf("invalid italic j bounds at phase %g: %dx%d, (%g,%g)", phase, bitmap.Width, bitmap.Height, bitmap.BearingX, bitmap.BearingY)
		}
		var above, below bool
		var mass, moment float64
		for i, alpha := range bitmap.Pixels {
			if alpha == 0 {
				continue
			}
			x, y := i%bitmap.Width, i/bitmap.Width
			if x == 0 || x == bitmap.Width-1 || y == 0 || y == bitmap.Height-1 {
				t.Fatalf("ink in gutter at (%d,%d), phase %g", x, y, phase)
			}
			above = above || float32(y) < bitmap.BearingY
			below = below || float32(y) >= bitmap.BearingY
			mass += float64(alpha)
			moment += float64(alpha) * (float64(bitmap.BearingX) + float64(x) + 0.5)
		}
		if !above || !below {
			t.Fatal("italic j must have ink on both sides of the baseline")
		}
		return moment / mass
	}
	base := inkCenter(0)
	for _, phase := range []float32{0.25, 0.5, 0.75} {
		if delta := inkCenter(phase) - base; math.Abs(delta-float64(phase)) > 0.04 {
			t.Errorf("phase %g moved ink by %g pixels", phase, delta)
		}
	}
}

func TestRasterWhitespaceAndInstructionFallback(t *testing.T) {
	withGoRasterizer(t)
	registry := NewFontRegistry()
	builtin, face := registry.ResolveFace("sans-serif", style.FontWeightNormal, false)
	custom, err := registry.RegisterTTF("sans-serif", style.FontWeightNormal, false, goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	hinted := registry.lookup(builtin).hintedFont()
	if hinted == nil {
		t.Fatal("Go Regular was not eligible for hinting")
	}
	for _, letter := range " \u00a0▒" {
		glyph, ok := face.NominalGlyph(letter)
		if !ok || hinted.instructed[glyph] {
			t.Fatalf("expected an uninstructed glyph for %q", letter)
		}
		for _, phase := range []float32{0, 0.5} {
			before, okBefore := registry.lookup(custom).rasterizeOutline(uint16(glyph), 19.5, 13, phase)
			after, okAfter := RasterizeGlyph(registry, builtin, uint16(glyph), 19.5, 13, phase)
			if !okBefore || !okAfter || !reflect.DeepEqual(before, after) {
				t.Fatalf("%q did not preserve its outline fallback at phase %g", letter, phase)
			}
			if empty := len(after.Pixels) == 0; empty != (letter != '▒') {
				t.Fatalf("unexpected empty bitmap=%t for %q", empty, letter)
			}
		}
	}
	if _, ok := RasterizeGlyph(registry, builtin, 65535, 19.5, 13, 0); ok {
		t.Fatal("out-of-range glyph ID unexpectedly produced a bitmap")
	}
}

func TestHintingErrorDeclinesRasterization(t *testing.T) {
	withGoRasterizer(t)
	data := bytes.Clone(goregular.TTF)
	loader, err := ot.NewLoader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	prep, err := loader.RawTable(ot.MustNewTag("prep"))
	if err != nil || len(prep) == 0 {
		t.Fatalf("missing prep program: %v", err)
	}
	index := bytes.Index(data, prep)
	if index < 0 {
		t.Fatal("prep program not found in source bytes")
	}
	data[index] = 0x83
	registry := NewFontRegistry()
	id, err := registry.RegisterTTF("invalid hint program", style.FontWeightNormal, false, data)
	if err != nil {
		t.Fatal(err)
	}
	record := registry.lookup(id)
	hinted := record.hintedFont()
	if hinted == nil {
		t.Fatal("font must parse before hinting fails")
	}
	glyph := uint16(hinted.font.Index('H'))
	if !hinted.instructed[glyph] {
		t.Fatal("test glyph has no instructions")
	}
	for range 2 {
		if _, ok := hinted.rasterize(glyph, 13, 0); ok {
			t.Fatal("a failed hinting program must decline rasterization")
		}
		got, ok := RasterizeGlyph(registry, id, glyph, 13, 13, 0)
		want, found := record.rasterizeOutline(glyph, 13, 13, 0)
		if !ok || !found || !reflect.DeepEqual(got, want) {
			t.Fatal("failed hinting must use the same face's outline")
		}
	}
}

func TestBuiltinHintFontCache(t *testing.T) {
	first, second := NewFontRegistry(), NewFontRegistry()
	seen := make(map[*hintedFont]bool)
	for family, records := range first.builtins {
		for _, record := range records {
			hinted := record.hintedFont()
			other := second.resolve(family, record.weight, record.italic)
			if hinted == nil || seen[hinted] || hinted != other.hintedFont() {
				t.Fatalf("bad builtin cache entry for %s weight %d italic=%t", family, record.weight, record.italic)
			}
			seen[hinted] = true
			face := record.newFace(13)
			for _, ch := range "HgjΩ" {
				glyph, ok := face.NominalGlyph(ch)
				if !ok || uint16(glyph) != uint16(hinted.font.Index(ch)) {
					t.Fatalf("different glyph IDs for %q in %s weight %d italic=%t", ch, family, record.weight, record.italic)
				}
			}
		}
	}
}

func TestWeightMatchingFollowsCSSOrder(t *testing.T) {
	r := NewFontRegistry()
	regular := r.resolve("sans-serif", style.FontWeightNormal, false)
	bold := r.resolve("sans-serif", style.FontWeightBold, false)
	for _, tc := range []struct {
		weight style.FontWeight
		want   *fontRecord
	}{
		{100, regular}, {300, regular}, {400, regular}, {500, regular},
		{600, bold}, {700, bold}, {900, bold},
	} {
		if got := r.resolve("sans-serif", tc.weight, false); got != tc.want {
			t.Errorf("weight %d resolved to weight %d, want %d", tc.weight, got.weight, tc.want.weight)
		}
	}
}

func TestHintingSkipsClearTypeAndHiDPI(t *testing.T) {
	withGoRasterizer(t)
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("sans-serif", style.FontWeightNormal, false)
	glyph, ok := face.NominalGlyph('H')
	if !ok {
		t.Fatal("missing glyph H")
	}
	record := registry.lookup(id)
	// At 2x HiDPI (including 10px->20ppem and 11px->22ppem) and above 20ppem,
	// hinted rasterization yields to crisp outlines.
	for _, tc := range []struct{ ppem, logical float32 }{
		{20, 10},
		{22, 11},
		{28, 14},
	} {
		got, ok := RasterizeGlyph(registry, id, uint16(glyph), tc.ppem, tc.logical, 0)
		want, found := record.rasterizeOutline(uint16(glyph), tc.ppem, tc.logical, 0)
		if !ok || !found || !reflect.DeepEqual(got, want) {
			t.Fatalf("expected ppem=%g logical=%g to use direct outline rasterization", tc.ppem, tc.logical)
		}
	}

	// Fonts with Microsoft ClearType/GDI device-metric tables (VDMX/LTSH) must skip v35 hinting.
	loader, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	var tables []ot.Table
	for _, tag := range loader.Tables() {
		raw, rerr := loader.RawTable(tag)
		if rerr != nil {
			t.Fatal(rerr)
		}
		tables = append(tables, ot.Table{Tag: tag, Content: raw})
	}
	for _, marker := range []string{"VDMX", "LTSH", "hdmx"} {
		withMarker := append(bytes.Clone(nil), ot.WriteTTF(append(append([]ot.Table(nil), tables...), ot.Table{
			Tag:     ot.MustNewTag(marker),
			Content: []byte{0, 0, 0, 0},
		}))...)
		reg := NewFontRegistry()
		cid, cerr := reg.RegisterTTF("device-metrics-"+marker, style.FontWeightNormal, false, withMarker)
		if cerr != nil {
			t.Fatalf("RegisterTTF(%s): %v", marker, cerr)
		}
		if reg.lookup(cid).hintedFont() != nil {
			t.Fatalf("font with %s table must not use v35 TrueType hinting", marker)
		}
	}
}

func TestNativeRasterizerEnvSwitch(t *testing.T) {
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("sans-serif", style.FontWeightNormal, false)
	glyph, ok := face.NominalGlyph('H')
	if !ok {
		t.Fatal("missing glyph H")
	}
	record := registry.lookup(id)
	outline, okOutline := record.rasterizeOutline(uint16(glyph), 28, 14, 0)
	if !okOutline {
		t.Fatal("outline rasterization failed")
	}

	defer SetRasterizer(RasterizerAuto)
	SetRasterizer(RasterizerGo)
	if nativeRasterizerEnabled() {
		t.Fatal("expected SetRasterizer(RasterizerGo) to disable native rasterization")
	}
	goBmp, okGo := RasterizeGlyph(registry, id, uint16(glyph), 28, 14, 0)
	if !okGo || !reflect.DeepEqual(goBmp, outline) {
		t.Fatal("SetRasterizer(RasterizerGo) did not use pure-Go rasterizer")
	}

	SetRasterizer(RasterizerNative)
	if !nativeRasterizerEnabled() {
		t.Fatal("expected SetRasterizer(RasterizerNative) to enable native rasterization")
	}
	nativeBmp, okNative := RasterizeGlyph(registry, id, uint16(glyph), 28, 14, 0)
	if !okNative || len(nativeBmp.Pixels) == 0 {
		t.Fatal("SetRasterizer(RasterizerNative) failed to rasterize")
	}
	if runtime.GOOS == "darwin" {
		if record.ensureNativeFace() == nil {
			t.Fatal("expected darwin native face to open")
		}
		if reflect.DeepEqual(nativeBmp, outline) {
			t.Fatal("expected CoreText rasterization to differ from pure-Go outline")
		}
	}

	SetRasterizer(RasterizerAuto)
	if !nativeRasterizerEnabled() {
		t.Fatal("expected default rasterizer selection to enable native rasterization")
	}
	if _, ok := RasterizeGlyph(registry, id, 65535, 19.5, 13, 0); ok {
		t.Fatal("out-of-range glyph ID unexpectedly produced a bitmap")
	}
}

func TestFontOriginTTCIndexPreservation(t *testing.T) {
	// Face 0 has only space (filtered out by hasRasterizableGlyphs),
	// Face 1 is Bold (700), Face 2 is Regular (400).
	// orderFallbackSources sorts Regular before Bold.
	// origin.faceIndex must stay 2 (Regular) and 1 (Bold), never 0/1!
	emptyFace := makeMappedTTF(t, goregular.TTF, map[rune]uint16{
		' ': lookupGID(t, goregular.TTF, ' '),
	})
	ttc := makeHintingTestTTC(emptyFace, gobold.TTF, goregular.TTF)

	reg := NewFontRegistry()
	ids, err := reg.RegisterFallbackTTC(ttc)
	if err != nil {
		t.Fatalf("RegisterFallbackTTC: %v", err)
	}
	if len(ids) != 2 {
		t.Fatalf("got %d fallback IDs, want 2", len(ids))
	}
	rec0 := reg.lookup(ids[0])
	rec1 := reg.lookup(ids[1])
	if rec0.weight != style.FontWeightNormal || rec0.origin.faceIndex != 2 {
		t.Fatalf("fallback[0] = weight %d faceIndex %d, want weight 400 faceIndex 2", rec0.weight, rec0.origin.faceIndex)
	}
	if rec1.weight != style.FontWeightSemiBold || rec1.origin.faceIndex != 1 {
		t.Fatalf("fallback[1] = weight %d faceIndex %d, want weight 600 faceIndex 1", rec1.weight, rec1.origin.faceIndex)
	}
	if rec0.origin.path != "" || len(rec0.origin.data) == 0 {
		t.Fatalf("expected in-memory origin.data without path, got path=%q len=%d", rec0.origin.path, len(rec0.origin.data))
	}

	dir := t.TempDir()
	ttcPath := filepath.Join(dir, "ordered.ttc")
	if err := os.WriteFile(ttcPath, ttc, 0o600); err != nil {
		t.Fatal(err)
	}

	pathReg := NewFontRegistry()
	// Native faces opened from a path keep the file open (DirectWrite locks
	// it) until they are closed, which would make TempDir's cleanup fail on
	// Windows. Cleanups run last-in first-out, so this runs before TempDir's.
	t.Cleanup(func() { closeNativeFaces(pathReg) })
	pathReg.AddFallbackPaths(ttcPath)
	primary := pathReg.resolve("sans-serif", style.FontWeightNormal, false)
	resolved := pathReg.resolveFallback('H', primary, false)
	if resolved == nil {
		t.Fatal("resolveFallback returned nil")
	}
	if resolved.origin.path != ttcPath {
		t.Fatalf("origin.path = %q, want %q", resolved.origin.path, ttcPath)
	}
	if resolved.origin.data != nil {
		t.Fatalf("path-backed font retained %d bytes in origin.data, want nil", len(resolved.origin.data))
	}
	if resolved.origin.faceIndex != 2 {
		t.Fatalf("path-backed origin.faceIndex = %d, want 2", resolved.origin.faceIndex)
	}
	gid, ok := resolved.font.NominalGlyph('H')
	if !ok {
		t.Fatal("missing 'H'")
	}
	if bmp, ok := RasterizeGlyph(pathReg, resolved.id, uint16(gid), 16, 16, 0); !ok || bmp.Width <= 0 || bmp.Height <= 0 {
		t.Fatalf("RasterizeGlyph on path-backed TTC failed: ok=%t %dx%d", ok, bmp.Width, bmp.Height)
	}
}

func TestNativeMacOSFonts(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-specific native font verification")
	}

	reg := NewSystemFontRegistry()
	shaper := NewShaper(reg)

	t.Run("SFNSWeights", func(t *testing.T) {
		lightID, lightFace := reg.ResolveFace("sans-serif", style.FontWeightLight, false)
		boldID, boldFace := reg.ResolveFace("sans-serif", style.FontWeightBold, false)
		if lightID == boldID {
			t.Fatal("expected distinct font records for weights 300 and 700")
		}
		lightRec := reg.lookup(lightID)
		boldRec := reg.lookup(boldID)
		if lightRec.origin.path == "" || lightRec.origin.data != nil {
			t.Fatalf("expected path-backed SFNS origin with nil data, got path=%q dataLen=%d", lightRec.origin.path, len(lightRec.origin.data))
		}
		if boldRec.origin.path == "" || boldRec.origin.data != nil {
			t.Fatalf("expected path-backed SFNS bold origin with nil data, got path=%q dataLen=%d", boldRec.origin.path, len(boldRec.origin.data))
		}
		gidL, _ := lightFace.NominalGlyph('H')
		gidB, _ := boldFace.NominalGlyph('H')
		bmpL, okL := RasterizeGlyph(reg, lightID, uint16(gidL), 24, 24, 0)
		bmpB, okB := RasterizeGlyph(reg, boldID, uint16(gidB), 24, 24, 0)
		if !okL || !okB {
			t.Fatalf("SFNS rasterization failed: light=%t bold=%t", okL, okB)
		}
		if sumAlpha(bmpB.Pixels) <= sumAlpha(bmpL.Pixels) {
			t.Fatalf("expected bold weight 700 alpha mass (%d) > light weight 300 (%d)", sumAlpha(bmpB.Pixels), sumAlpha(bmpL.Pixels))
		}
	})

	t.Run("SFNSItalic", func(t *testing.T) {
		id, face := reg.ResolveFace("sans-serif", style.FontWeightNormal, true)
		gid, ok := face.NominalGlyph('f')
		if !ok {
			t.Fatal("missing italic 'f'")
		}
		bmp, ok := RasterizeGlyph(reg, id, uint16(gid), 20, 20, 0)
		if !ok || bmp.Width <= 0 || bmp.Height <= 0 || sumAlpha(bmp.Pixels) == 0 {
			t.Fatalf("SFNSItalic 'f' failed: ok=%t %dx%d", ok, bmp.Width, bmp.Height)
		}
	})

	t.Run("MenloTTC", func(t *testing.T) {
		id, face := reg.ResolveFace("monospace", style.FontWeightNormal, false)
		rec := reg.lookup(id)
		if rec.origin.path == "" || rec.origin.data != nil {
			t.Fatalf("expected path-backed Menlo origin with nil data, got path=%q dataLen=%d", rec.origin.path, len(rec.origin.data))
		}
		gid, ok := face.NominalGlyph('H')
		if !ok {
			t.Fatal("missing Menlo 'H'")
		}
		for _, ppem := range []float32{11, 14} {
			bmp, ok := RasterizeGlyph(reg, id, uint16(gid), ppem, ppem, 0)
			if !ok || bmp.Width <= 0 || bmp.Height <= 0 || sumAlpha(bmp.Pixels) == 0 {
				t.Fatalf("Menlo %gpx failed: ok=%t %dx%d", ppem, ok, bmp.Width, bmp.Height)
			}
		}
	})

	t.Run("AppleColorEmojiTTC", func(t *testing.T) {
		c := style.S().FontSize(16).Apply(style.DefaultStyle())
		line := shaper.ShapeGlyphs("❤️", &c)
		if len(line.Glyphs) == 0 {
			t.Fatal("no glyphs shaped for heart emoji")
		}
		g := line.Glyphs[0]
		rec := reg.lookup(g.FontID)
		if rec.origin.path == "" || rec.origin.data != nil {
			t.Fatalf("emoji font retained bytes in origin.data (path=%q len=%d)", rec.origin.path, len(rec.origin.data))
		}
		bmp, ok := RasterizeGlyph(reg, g.FontID, g.GlyphID, 32, 16, 0)
		if !ok || !bmp.IsColor || bmp.Width <= 0 || bmp.Height <= 0 || len(bmp.Pixels) != bmp.Width*bmp.Height*4 {
			t.Fatalf("Apple Color Emoji rasterize failed: ok=%t color=%t %dx%d len=%d", ok, bmp.IsColor, bmp.Width, bmp.Height, len(bmp.Pixels))
		}
		var sumR, sumA uint64
		for i := 0; i < len(bmp.Pixels); i += 4 {
			sumR += uint64(bmp.Pixels[i])
			sumA += uint64(bmp.Pixels[i+3])
		}
		if sumR == 0 || sumA == 0 {
			t.Fatalf("expected non-zero red/alpha in heart emoji, got sumR=%d sumA=%d", sumR, sumA)
		}
	})

	t.Run("EmbeddedGoRegular", func(t *testing.T) {
		memReg := NewFontRegistry()
		id, face := memReg.ResolveFace("sans-serif", style.FontWeightNormal, false)
		gid, ok := face.NominalGlyph('H')
		if !ok {
			t.Fatal("missing 'H'")
		}
		bmp, ok := RasterizeGlyph(memReg, id, uint16(gid), 16, 16, 0)
		if !ok || bmp.Width <= 0 || bmp.Height <= 0 || sumAlpha(bmp.Pixels) == 0 {
			t.Fatalf("embedded goregular native rasterize failed: ok=%t %dx%d", ok, bmp.Width, bmp.Height)
		}
	})
}

func TestNativeRasterizerCalibration(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS CoreText vs pure-Go calibration check")
	}

	type stats struct {
		w, h    int
		bx, by  float32
		nonZero int
		maxVal  byte
		meanNZ  float64
	}
	measure := func(bmp GlyphBitmap) stats {
		var nz int
		var sum uint64
		var mx byte
		for _, p := range bmp.Pixels {
			if p > 0 {
				nz++
				sum += uint64(p)
				if p > mx {
					mx = p
				}
			}
		}
		mean := 0.0
		if nz > 0 {
			mean = float64(sum) / float64(nz)
		}
		return stats{bmp.Width, bmp.Height, bmp.BearingX, bmp.BearingY, nz, mx, mean}
	}

	reg := NewSystemFontRegistry()
	for _, tc := range []struct {
		name   string
		italic bool
		ch     rune
	}{
		{"SFNS_H", false, 'H'},
		{"SFNS_m", false, 'm'},
		{"SFNSItalic_f", true, 'f'},
	} {
		id, face := reg.ResolveFace("sans-serif", style.FontWeightNormal, tc.italic)
		gid, ok := face.NominalGlyph(tc.ch)
		if !ok {
			t.Fatalf("missing %s", tc.name)
		}
		for _, ppem := range []float32{14, 44} {
			SetRasterizer(RasterizerNative)
			natBmp, okN := RasterizeGlyph(reg, id, uint16(gid), ppem, ppem, 0)
			SetRasterizer(RasterizerGo)
			goBmp, okG := RasterizeGlyph(reg, id, uint16(gid), ppem, ppem, 0)
			SetRasterizer(RasterizerAuto)

			if !okN || !okG {
				t.Fatalf("%s @ %gpx failed: native=%t go=%t", tc.name, ppem, okN, okG)
			}
			ns := measure(natBmp)
			gs := measure(goBmp)
			t.Logf("%s @ %gpx | CoreText: %dx%d bearing=(%.1f,%.1f) nz=%d max=%d meanNZ=%.1f | PureGo: %dx%d bearing=(%.1f,%.1f) nz=%d max=%d meanNZ=%.1f",
				tc.name, ppem,
				ns.w, ns.h, ns.bx, ns.by, ns.nonZero, ns.maxVal, ns.meanNZ,
				gs.w, gs.h, gs.bx, gs.by, gs.nonZero, gs.maxVal, gs.meanNZ)
			if ns.nonZero == 0 || ns.maxVal < 200 {
				t.Fatalf("%s @ %gpx produced weak CoreText coverage: max=%d nz=%d", tc.name, ppem, ns.maxVal, ns.nonZero)
			}
		}
	}
}

func sumAlpha(pix []byte) uint64 {
	var total uint64
	for _, p := range pix {
		total += uint64(p)
	}
	return total
}

func BenchmarkRasterizeGlyphNative(b *testing.B) {
	SetRasterizer(RasterizerNative)
	defer SetRasterizer(RasterizerAuto)
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("sans-serif", style.FontWeightBold, false)
	glyph, ok := face.NominalGlyph('g')
	if !ok {
		b.Fatal("missing g")
	}
	if _, ok := RasterizeGlyph(registry, id, uint16(glyph), 28, 14, 0.5); !ok {
		b.Fatal("warmup failed")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, ok := RasterizeGlyph(registry, id, uint16(glyph), 28, 14, 0.5); !ok {
			b.Fatal("rasterization failed")
		}
	}
}

func BenchmarkRasterizeGlyphGo(b *testing.B) {
	SetRasterizer(RasterizerGo)
	defer SetRasterizer(RasterizerAuto)
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("sans-serif", style.FontWeightBold, false)
	glyph, ok := face.NominalGlyph('g')
	if !ok {
		b.Fatal("missing g")
	}
	if _, ok := RasterizeGlyph(registry, id, uint16(glyph), 28, 14, 0.5); !ok {
		b.Fatal("warmup failed")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, ok := RasterizeGlyph(registry, id, uint16(glyph), 28, 14, 0.5); !ok {
			b.Fatal("rasterization failed")
		}
	}
}
