package text

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"testing"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/masterkeysrd/kite/gfx/style"
	"golang.org/x/image/font/gofont/goregular"
)

func TestSmallGoGlyphEdgeCoverage(t *testing.T) {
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
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("sans-serif", style.FontWeightNormal, false)
	glyph, ok := face.NominalGlyph('H')
	if !ok {
		t.Fatal("missing glyph H")
	}
	record := registry.lookup(id)
	// Above 22 ppem (e.g. 14px @ 2x = 28ppem), hinted rasterization yields to crisp outlines.
	got, ok := RasterizeGlyph(registry, id, uint16(glyph), 28, 14, 0)
	want, found := record.rasterizeOutline(uint16(glyph), 28, 14, 0)
	if !ok || !found || !reflect.DeepEqual(got, want) {
		t.Fatal("expected HiDPI ppem > 22 to use direct outline rasterization")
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
	for _, marker := range []string{"VDMX", "LTSH"} {
		withMarker := append(bytes.Clone(nil), ot.WriteTTF(append(append([]ot.Table(nil), tables...), ot.Table{
			Tag:     ot.MustNewTag(marker),
			Content: []byte{0, 0, 0, 0},
		}))...)
		reg := NewFontRegistry()
		cid, cerr := reg.RegisterTTF("cleartype-"+marker, style.FontWeightNormal, false, withMarker)
		if cerr != nil {
			t.Fatalf("RegisterTTF(%s): %v", marker, cerr)
		}
		if reg.lookup(cid).hintedFont() != nil {
			t.Fatalf("font with %s table must not use v35 TrueType hinting", marker)
		}
	}
}
