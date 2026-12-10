package text

import (
	"bytes"
	"encoding/binary"
	"os"
	"reflect"
	"slices"
	"testing"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/masterkeysrd/kite/gfx/style"
)

func testTables(withHVAR bool, salt byte) []ot.Table {
	tables := []ot.Table{
		{Tag: ot.MustNewTag("cmap"), Content: bytes.Repeat([]byte{1 + salt}, 12)},
		{Tag: ot.MustNewTag("fvar"), Content: bytes.Repeat([]byte{2 + salt}, 16)},
		{Tag: ot.MustNewTag("glyf"), Content: bytes.Repeat([]byte{3 + salt}, 20)},
		{Tag: ot.MustNewTag("gvar"), Content: bytes.Repeat([]byte{4 + salt}, 24)},
	}
	if withHVAR {
		tables = append(tables, ot.Table{
			Tag:     ot.MustNewTag("HVAR"),
			Content: bytes.Repeat([]byte{5 + salt}, 8),
		})
	}
	return tables
}

// buildTTC assembles a collection whose table offsets are absolute, as the
// format requires.
func buildTTC(faces ...[]ot.Table) []byte {
	headerSize := 12 + 4*len(faces)
	offsets := make([]uint32, len(faces))
	next := headerSize
	for i, tables := range faces {
		offsets[i] = uint32(next)
		next += 12 + 16*len(tables)
	}
	out := make([]byte, next)
	copy(out, "ttcf")
	binary.BigEndian.PutUint32(out[4:], 0x00010000)
	binary.BigEndian.PutUint32(out[8:], uint32(len(faces)))
	for i, off := range offsets {
		binary.BigEndian.PutUint32(out[12+4*i:], off)
	}
	for i, tables := range faces {
		dir := int(offsets[i])
		binary.BigEndian.PutUint32(out[dir:], 0x00010000)
		binary.BigEndian.PutUint16(out[dir+4:], uint16(len(tables)))
		for j, table := range tables {
			entry := dir + 12 + 16*j
			binary.BigEndian.PutUint32(out[entry:], uint32(table.Tag))
			binary.BigEndian.PutUint32(out[entry+8:], uint32(len(out)))
			binary.BigEndian.PutUint32(out[entry+12:], uint32(len(table.Content)))
			out = append(out, table.Content...)
			out = append(out, make([]byte, -len(table.Content)&3)...)
		}
	}
	return out
}

func TestTableFilterHidesGvar(t *testing.T) {
	gvar, hvar := ot.MustNewTag("gvar"), ot.MustNewTag("HVAR")
	tests := []struct {
		name       string
		data       []byte
		wantHidden []bool
	}{
		{"single", ot.WriteTTF(testTables(true, 0)), []bool{true}},
		{"single without HVAR", ot.WriteTTF(testTables(false, 0)), []bool{false}},
		{
			"collection",
			buildTTC(testTables(true, 0), testTables(false, 10), testTables(true, 20)),
			[]bool{true, false, true},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			filter := newTableFilter(bytes.NewReader(tc.data), int64(len(tc.data)))
			filtered, err := ot.NewLoaders(filter)
			if err != nil {
				t.Fatalf("filtered NewLoaders: %v", err)
			}
			plain, err := ot.NewLoaders(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatalf("plain NewLoaders: %v", err)
			}
			if len(filtered) != len(plain) || len(filtered) != len(tc.wantHidden) {
				t.Fatalf("faces = %d/%d, want %d", len(filtered), len(plain), len(tc.wantHidden))
			}
			for i, want := range tc.wantHidden {
				if got := filter.hidden[i]; got != want {
					t.Errorf("face %d hidden = %v, want %v", i, got, want)
				}
				if got := filtered[i].HasTable(gvar); got == want {
					t.Errorf("face %d HasTable(gvar) = %v, want %v", i, got, !want)
				}
				if got, want := filtered[i].HasTable(hvar), plain[i].HasTable(hvar); got != want {
					t.Errorf("face %d HasTable(HVAR) = %v, want %v", i, got, want)
				}
				for _, tag := range plain[i].Tables() {
					if tag == gvar && want {
						continue
					}
					if !filtered[i].HasTable(tag) {
						t.Errorf("face %d lost table %v", i, tag)
						continue
					}
					got, err1 := filtered[i].RawTable(tag)
					exp, err2 := plain[i].RawTable(tag)
					if err1 != nil || err2 != nil || !bytes.Equal(got, exp) {
						t.Errorf("face %d table %v differs (%v, %v)", i, tag, err1, err2)
					}
				}
			}
		})
	}
}

func TestTableFilterIgnoresOtherFormats(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"short", []byte("OTTO")},
		{"unknown", bytes.Repeat([]byte{7}, 64)},
		{"empty collection", append([]byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x00"), 0, 0, 0, 0)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			filter := newTableFilter(bytes.NewReader(tc.data), int64(len(tc.data)))
			if len(filter.hide) != 0 || len(filter.hidden) != 0 {
				t.Fatalf("hide = %v, hidden = %v, want none", filter.hide, filter.hidden)
			}
		})
	}
}

func TestTableFilterReadAtOverlap(t *testing.T) {
	data := ot.WriteTTF(testTables(true, 0))
	filter := newTableFilter(bytes.NewReader(data), int64(len(data)))
	if len(filter.hide) != 1 {
		t.Fatalf("hide = %v, want one entry", filter.hide)
	}
	pos := filter.hide[0]
	for start := pos - 5; start <= pos+5; start++ {
		buf := make([]byte, 6)
		n, err := filter.ReadAt(buf, start)
		if err != nil || n != len(buf) {
			t.Fatalf("ReadAt(%d) = %d, %v", start, n, err)
		}
		want := slices.Clone(data[start : start+6])
		for k, b := range hiddenGvarTag {
			if idx := pos + int64(k) - start; idx >= 0 && idx < 6 {
				want[idx] = b
			}
		}
		if !bytes.Equal(buf, want) {
			t.Errorf("ReadAt(%d) = %q, want %q", start, buf, want)
		}
	}
}

func systemVariableSources(t *testing.T) (path string, filtered, plain []fontSource) {
	t.Helper()
	sans, mono := systemFontPaths()
	for _, candidate := range append(sans, mono...) {
		file, err := os.Open(candidate)
		if err != nil {
			continue
		}
		info, err := file.Stat()
		if err != nil {
			_ = file.Close()
			continue
		}
		hidden := len(newTableFilter(file, info.Size()).hidden) > 0
		_ = file.Close()
		if !hidden {
			continue
		}
		filtered, err1 := readCollection(nil, candidate)
		data, err2 := os.ReadFile(candidate)
		if err1 != nil || err2 != nil {
			continue
		}
		plain, err := readCollectionFrom(bytes.NewReader(data), nil, candidate, nil)
		if err != nil {
			continue
		}
		return candidate, filtered, plain
	}
	t.Skip("no variable system font with gvar and HVAR")
	return "", nil, nil
}

func registryFor(sources []fontSource) *FontRegistry {
	registry := NewFontRegistry()
	for _, source := range sources {
		record := registry.addSource(source)
		registry.families["sans-serif"] = append(registry.families["sans-serif"], record)
	}
	return registry
}

func TestFilteredSystemFontLoadsFullFontLazily(t *testing.T) {
	_, filtered, plain := systemVariableSources(t)
	for i, source := range filtered {
		if source.full == nil {
			t.Fatalf("face %d has no lazy full font", i)
		}
		if source.rasterFont() == source.font {
			t.Errorf("face %d raster font is the filtered font", i)
		}
	}
	for i, source := range plain {
		if source.full != nil {
			t.Errorf("unfiltered face %d has a lazy full font", i)
		}
	}
}

func TestFilteredShapingMatchesUnfiltered(t *testing.T) {
	_, filtered, plain := systemVariableSources(t)
	fRegistry, pRegistry := registryFor(filtered), registryFor(plain)
	fShaper, pShaper := NewShaper(fRegistry), NewShaper(pRegistry)
	texts := []string{
		"Hello, World! fi fl AV To",
		"e\u0301 a\u0308 o\u0302 \u00e9\u00f1 0123456789",
		"The quick brown fox jumps over the lazy dog",
	}
	for weight := style.FontWeight(100); weight <= 900; weight += 100 {
		for _, size := range []float32{11, 14, 24} {
			computed := style.DefaultStyle()
			computed.FontFamily = "sans-serif"
			computed.FontWeight = weight
			computed.FontSize = size
			for _, text := range texts {
				got := fShaper.ShapeGlyphs(text, &computed)
				want := pShaper.ShapeGlyphs(text, &computed)
				if len(got.Glyphs) == 0 {
					t.Fatalf("weight %d: no glyphs for %q", weight, text)
				}
				if !reflect.DeepEqual(got.Glyphs, want.Glyphs) {
					t.Errorf("weight %d size %g %q: glyphs differ", weight, size, text)
				}
				if got.AscentPx != want.AscentPx || got.DescentPx != want.DescentPx ||
					got.LineHeightPx != want.LineHeightPx {
					t.Errorf("weight %d size %g %q: metrics differ", weight, size, text)
				}
			}
		}
	}
}

func TestFilteredGoRasterMatchesUnfiltered(t *testing.T) {
	_, filtered, plain := systemVariableSources(t)
	previous := CurrentRasterizer()
	SetRasterizer(RasterizerGo)
	t.Cleanup(func() { SetRasterizer(previous) })

	fRegistry, pRegistry := registryFor(filtered), registryFor(plain)
	for _, weight := range []style.FontWeight{400, 700} {
		fID, fFace := fRegistry.ResolveFace("sans-serif", weight, false)
		pID, pFace := pRegistry.ResolveFace("sans-serif", weight, false)
		for _, letter := range "agWR&@" {
			glyph, ok := fFace.NominalGlyph(letter)
			if pGlyph, pOK := pFace.NominalGlyph(letter); !ok || !pOK || glyph != pGlyph {
				t.Fatalf("weight %d: glyph for %q differs", weight, letter)
			}
			for _, ppem := range []float32{14, 32} {
				got, gotOK := RasterizeGlyph(fRegistry, fID, uint16(glyph), ppem, ppem, 0.25)
				want, wantOK := RasterizeGlyph(pRegistry, pID, uint16(glyph), ppem, ppem, 0.25)
				if !gotOK || !wantOK || len(got.Pixels) == 0 {
					t.Fatalf("weight %d %q: rasterize = %v/%v", weight, letter, gotOK, wantOK)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("weight %d %q ppem %g: bitmaps differ", weight, letter, ppem)
				}
			}
		}
	}
	regular, _ := fRegistry.ResolveFace("sans-serif", 400, false)
	bold, boldFace := fRegistry.ResolveFace("sans-serif", 700, false)
	glyph, _ := boldFace.NominalGlyph('a')
	a, _ := RasterizeGlyph(fRegistry, regular, uint16(glyph), 32, 32, 0)
	b, _ := RasterizeGlyph(fRegistry, bold, uint16(glyph), 32, 32, 0)
	if bytes.Equal(a.Pixels, b.Pixels) {
		t.Error("weight 700 renders like weight 400; variations were not applied")
	}
}

func BenchmarkLoadSystemSans(b *testing.B) {
	sans, _ := systemFontPaths()
	if len(sans) == 0 {
		b.Skip("no system sans-serif font")
	}
	b.ReportAllocs()
	for b.Loop() {
		registry := NewSystemFontRegistry()
		_, face := registry.ResolveFace("sans-serif", 400, false)
		if face == nil {
			b.Fatal("no face")
		}
	}
}
