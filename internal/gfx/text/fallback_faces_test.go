package text

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/masterkeysrd/kite/gfx/style"
	"golang.org/x/image/font/gofont/goregular"
)

// gposWithLookup is a GPOS table with one lookup without subtables: enough
// for go-text to report GPOS lookups and for harfbuzz to apply GPOS.
var gposWithLookup = []byte{
	0, 1, 0, 0, // version
	0, 10, 0, 12, 0, 14, // script, feature and lookup list offsets
	0, 0, // no scripts
	0, 0, // no features
	0, 1, 0, 4, // one lookup, at offset 4
	0, 1, 0, 0, 0, 0, // lookup type, flag, no subtables
}

// gposWithoutLookups has a lookup list that is empty.
var gposWithoutLookups = []byte{
	0, 1, 0, 0,
	0, 10, 0, 12, 0, 14,
	0, 0, 0, 0, 0, 0,
}

func outlineTestTables(gpos []byte, variable, hvar bool, salt byte) []ot.Table {
	tables := []ot.Table{
		{Tag: ot.MustNewTag("cmap"), Content: bytes.Repeat([]byte{1 + salt}, 12)},
		{Tag: ot.MustNewTag("glyf"), Content: bytes.Repeat([]byte{3 + salt}, 20)},
		{Tag: ot.MustNewTag("loca"), Content: bytes.Repeat([]byte{4 + salt}, 8)},
		{Tag: ot.MustNewTag("CFF "), Content: bytes.Repeat([]byte{5 + salt}, 16)},
		{Tag: ot.MustNewTag("CFF2"), Content: bytes.Repeat([]byte{6 + salt}, 16)},
		{Tag: ot.MustNewTag("hmtx"), Content: bytes.Repeat([]byte{7 + salt}, 8)},
	}
	if gpos != nil {
		tables = append(tables, ot.Table{Tag: ot.MustNewTag("GPOS"), Content: gpos})
	}
	if variable {
		tables = append(tables,
			ot.Table{Tag: ot.MustNewTag("fvar"), Content: bytes.Repeat([]byte{8 + salt}, 16)},
			ot.Table{Tag: ot.MustNewTag("gvar"), Content: bytes.Repeat([]byte{9 + salt}, 16)},
		)
	}
	if hvar {
		tables = append(tables, ot.Table{
			Tag:     ot.MustNewTag("HVAR"),
			Content: bytes.Repeat([]byte{10 + salt}, 8),
		})
	}
	return tables
}

func TestTableFilterHidesOutlines(t *testing.T) {
	outlineTags := []ot.Tag{
		ot.MustNewTag("glyf"), ot.MustNewTag("loca"),
		ot.MustNewTag("CFF "), ot.MustNewTag("CFF2"),
	}
	hiddenTags := [][4]byte{hiddenGlyfTag, hiddenLocaTag, hiddenCFFTag, hiddenCFF2Tag}
	tests := []struct {
		name  string
		faces [][]ot.Table
		want  []bool
	}{
		{"static with GPOS lookups", [][]ot.Table{outlineTestTables(gposWithLookup, false, false, 0)}, []bool{true}},
		{"static without GPOS", [][]ot.Table{outlineTestTables(nil, false, false, 0)}, []bool{false}},
		{"empty GPOS", [][]ot.Table{outlineTestTables(gposWithoutLookups, false, false, 0)}, []bool{false}},
		{"variable without HVAR", [][]ot.Table{outlineTestTables(gposWithLookup, true, false, 0)}, []bool{false}},
		{"variable with HVAR", [][]ot.Table{outlineTestTables(gposWithLookup, true, true, 0)}, []bool{true}},
		{
			"collection",
			[][]ot.Table{
				outlineTestTables(gposWithLookup, false, false, 0),
				outlineTestTables(nil, false, false, 10),
				outlineTestTables(gposWithLookup, true, false, 20),
				outlineTestTables(gposWithLookup, true, true, 30),
			},
			[]bool{true, false, false, true},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var data []byte
			if len(tc.faces) == 1 {
				data = ot.WriteTTF(sortedTables(tc.faces[0]))
			} else {
				data = buildTTC(tc.faces...)
			}
			filter := newTableFilter(bytes.NewReader(data), int64(len(data)))
			filtered, err := ot.NewLoaders(filter)
			if err != nil {
				t.Fatalf("filtered NewLoaders: %v", err)
			}
			plain, err := ot.NewLoaders(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("plain NewLoaders: %v", err)
			}
			if len(filtered) != len(tc.want) || len(plain) != len(tc.want) {
				t.Fatalf("faces = %d/%d, want %d", len(filtered), len(plain), len(tc.want))
			}
			for i, want := range tc.want {
				if got := hasHiddenOutlines(filtered[i]); got != want {
					t.Errorf("face %d hasHiddenOutlines = %v, want %v", i, got, want)
				}
				for k, tag := range outlineTags {
					if !plain[i].HasTable(tag) {
						continue
					}
					if got := filtered[i].HasTable(tag); got == want {
						t.Errorf("face %d HasTable(%v) = %v, want %v", i, tag, got, !want)
					}
					if got := filtered[i].HasTable(tagOf(hiddenTags[k])); got != want {
						t.Errorf("face %d HasTable(hidden %v) = %v, want %v", i, tag, got, want)
					}
				}
				for _, tag := range plain[i].Tables() {
					if slices.Contains(outlineTags, tag) && want {
						continue
					}
					if tag == tagGvar && plain[i].HasTable(tagHVAR) {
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

func sortedTables(tables []ot.Table) []ot.Table {
	out := slices.Clone(tables)
	slices.SortFunc(out, func(a, b ot.Table) int { return int(a.Tag) - int(b.Tag) })
	return out
}

// goRegularTables returns the tables of Go Regular, sorted by tag, with
// replace substituted or added.
func goRegularTables(t *testing.T, replace map[string][]byte) []ot.Table {
	t.Helper()
	loader, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	var tables []ot.Table
	for _, tag := range loader.Tables() {
		if _, ok := replace[tag.String()]; ok {
			continue
		}
		content, err := loader.RawTable(tag)
		if err != nil {
			t.Fatal(err)
		}
		tables = append(tables, ot.Table{Tag: tag, Content: content})
	}
	for name, content := range replace {
		tables = append(tables, ot.Table{Tag: ot.MustNewTag(name), Content: content})
	}
	return sortedTables(tables)
}

// cmapFormat12 maps each rune of mapping to the glyph it is paired with.
func cmapFormat12(mapping ...[2]uint32) []byte {
	out := make([]byte, 12+16+12*len(mapping))
	binary.BigEndian.PutUint16(out[2:], 1)
	binary.BigEndian.PutUint16(out[4:], 3)
	binary.BigEndian.PutUint16(out[6:], 10)
	binary.BigEndian.PutUint32(out[8:], 12)
	sub := out[12:]
	binary.BigEndian.PutUint16(sub[0:], 12)
	binary.BigEndian.PutUint32(sub[4:], uint32(len(sub)))
	binary.BigEndian.PutUint32(sub[12:], uint32(len(mapping)))
	for i, pair := range mapping {
		group := sub[16+12*i:]
		binary.BigEndian.PutUint32(group[0:], pair[0])
		binary.BigEndian.PutUint32(group[4:], pair[0])
		binary.BigEndian.PutUint32(group[8:], pair[1])
	}
	return out
}

func os2WithWeight(t *testing.T, weight uint16) []byte {
	t.Helper()
	loader, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := loader.RawTable(ot.MustNewTag("OS/2"))
	if err != nil {
		t.Fatal(err)
	}
	raw = slices.Clone(raw)
	binary.BigEndian.PutUint16(raw[4:], weight)
	return raw
}

func writeFont(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFontWithoutOutlinesShapesLikeFull(t *testing.T) {
	data := ot.WriteTTF(goRegularTables(t, map[string][]byte{"GPOS": gposWithLookup}))
	path := writeFont(t, "gpos.ttf", data)

	filtered, err := readCollection(nil, path)
	if err != nil {
		t.Fatalf("filtered read: %v", err)
	}
	plain, err := readCollectionFrom(bytes.NewReader(data), nil, path, nil)
	if err != nil {
		t.Fatalf("plain read: %v", err)
	}
	if len(filtered) != 1 || len(plain) != 1 {
		t.Fatalf("faces = %d/%d, want 1", len(filtered), len(plain))
	}
	source := filtered[0]
	if source.full == nil || source.rasterFont() == source.font {
		t.Fatal("filtered face does not load its full font lazily")
	}
	gid, ok := source.font.NominalGlyph('a')
	if !ok {
		t.Fatal("no glyph for a")
	}
	if _, ok := font.NewFace(source.font).GlyphDataOutline(gid); ok {
		t.Error("filtered font still has outlines")
	}
	if _, ok := font.NewFace(source.rasterFont()).GlyphDataOutline(gid); !ok {
		t.Error("raster font has no outlines")
	}
	if plain[0].full != nil {
		t.Error("unfiltered face has a lazy full font")
	}

	fShaper, pShaper := NewShaper(registryFor(filtered)), NewShaper(registryFor(plain))
	texts := []string{
		"Hello, World! fi fl AV To",
		"e\u0301 a\u0308 o\u0302 \u00e9\u00f1 0123456789",
		"The quick brown fox jumps over the lazy dog",
		"\u2190 \u2713 \u2022",
	}
	for _, size := range []float32{11, 14, 24} {
		computed := style.DefaultStyle()
		computed.FontFamily = "sans-serif"
		computed.FontSize = size
		for _, text := range texts {
			got := fShaper.ShapeGlyphs(text, &computed)
			want := pShaper.ShapeGlyphs(text, &computed)
			if len(got.Glyphs) == 0 {
				t.Fatalf("size %g: no glyphs for %q", size, text)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("size %g %q: shaped lines differ", size, text)
			}
		}
	}
}

func TestSystemFallbackShapingMatchesWithoutOutlines(t *testing.T) {
	texts := []string{
		"Hello, World! fi fl AV To 0123456789",
		"\u2190 Back  \u2713 done  \u2022 item  \u2192 next  \u2318K",
		"e\u0301 a\u0308 o\u0302",
		"\u65e5\u672c\u8a9e\u306e\u30c6\u30ad\u30b9\u30c8 \ud55c\uad6d\uc5b4 \u4e2d\u6587",
		"\u0627\u0644\u0639\u0631\u0628\u064a\u0629 \u05e2\u05d1\u05e8\u05d9\u05ea",
	}
	tested := 0
	for _, path := range systemFallbackFontPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		filtered, err1 := readCollection(nil, path)
		plain, err2 := readCollectionFrom(bytes.NewReader(data), nil, path, nil)
		if err1 != nil || err2 != nil || len(filtered) != len(plain) {
			continue
		}
		for i := range min(len(filtered), 3) {
			if filtered[i].full == nil {
				continue
			}
			fShaper := NewShaper(registryFor(filtered[i : i+1]))
			pShaper := NewShaper(registryFor(plain[i : i+1]))
			computed := style.DefaultStyle()
			computed.FontFamily = "sans-serif"
			for _, text := range texts {
				got := fShaper.ShapeGlyphs(text, &computed)
				want := pShaper.ShapeGlyphs(text, &computed)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s face %d %q: shaped lines differ", path, i, text)
				}
			}
			tested++
		}
	}
	if tested == 0 {
		t.Skip("no system fallback font without outlines")
	}
}

func TestFilteredOutlineFontRasterMatchesUnfiltered(t *testing.T) {
	data := ot.WriteTTF(goRegularTables(t, map[string][]byte{"GPOS": gposWithLookup}))
	path := writeFont(t, "gpos.ttf", data)
	filtered, err := readCollection(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := readCollectionFrom(bytes.NewReader(data), nil, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	previous := CurrentRasterizer()
	SetRasterizer(RasterizerGo)
	t.Cleanup(func() { SetRasterizer(previous) })

	fRegistry, pRegistry := registryFor(filtered), registryFor(plain)
	fID, fFace := fRegistry.ResolveFace("sans-serif", 400, false)
	pID, pFace := pRegistry.ResolveFace("sans-serif", 400, false)
	for _, letter := range "agWR&@" {
		glyph, ok := fFace.NominalGlyph(letter)
		if pGlyph, pOK := pFace.NominalGlyph(letter); !ok || !pOK || glyph != pGlyph {
			t.Fatalf("glyph for %q differs", letter)
		}
		for _, ppem := range []float32{14, 32} {
			got, gotOK := RasterizeGlyph(fRegistry, fID, uint16(glyph), ppem, ppem, 0.25)
			want, wantOK := RasterizeGlyph(pRegistry, pID, uint16(glyph), ppem, ppem, 0.25)
			if !gotOK || !wantOK || len(got.Pixels) == 0 {
				t.Fatalf("%q: rasterize = %v/%v", letter, gotOK, wantOK)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%q ppem %g: bitmaps differ", letter, ppem)
			}
		}
	}
}

// collectionFace is a Go Regular face whose cmap maps only runes, all to
// glyph 3, and whose OS/2 weight is weight.
func collectionFace(t *testing.T, weight uint16, runes ...rune) []ot.Table {
	t.Helper()
	pairs := make([][2]uint32, len(runes))
	for i, r := range runes {
		pairs[i] = [2]uint32{uint32(r), 3}
	}
	return goRegularTables(t, map[string][]byte{
		"cmap": cmapFormat12(pairs...),
		"OS/2": os2WithWeight(t, weight),
		"GPOS": gposWithLookup,
	})
}

func TestScanFallbackFileParsesOnlyCmaps(t *testing.T) {
	path := writeFont(t, "faces.ttc", buildTTC(
		collectionFace(t, 700, 0x4e00),
		collectionFace(t, 400, 0x4e01),
		collectionFace(t, 400, 0x4e02),
	))
	faces, err := scanFallbackFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var order []int
	for _, face := range faces {
		order = append(order, face.index)
	}
	if want := []int{1, 2, 0}; !slices.Equal(order, want) {
		t.Errorf("face order = %v, want %v (closest to Regular first)", order, want)
	}
	for _, face := range faces {
		for r := rune(0x4e00); r <= 0x4e02; r++ {
			want := int(r-0x4e00) == face.index
			if got := face.has(r); got != want {
				t.Errorf("face %d has(%U) = %v, want %v", face.index, r, got, want)
			}
		}
	}
}

func TestResolveFallbackLoadsOnlyTheFaceWithTheRune(t *testing.T) {
	path := writeFont(t, "faces.ttc", buildTTC(
		collectionFace(t, 400, 0x4e00),
		collectionFace(t, 400, 0x4e01),
		collectionFace(t, 400, 0x4e02),
	))
	reg := NewFontRegistry()
	reg.AddFallbackPaths(path)
	primary := reg.resolve("sans-serif", 400, false)

	steps := []struct {
		ch          rune
		wantFace    int
		wantLoaded  int
		wantPending int
	}{
		{0x4e01, 1, 1, 2},
		{0x4e01, 1, 1, 2},
		{0x4e02, 2, 2, 1},
		{0x4e00, 0, 3, 0},
	}
	for _, step := range steps {
		rec := reg.resolveFallback(step.ch, primary, false)
		if rec == nil {
			t.Fatalf("resolveFallback(%U) = nil", step.ch)
		}
		if rec.origin.faceIndex != step.wantFace || rec.origin.path != path {
			t.Errorf("resolveFallback(%U) face = %d in %q, want %d", step.ch,
				rec.origin.faceIndex, rec.origin.path, step.wantFace)
		}
		if len(reg.fallbacks) != step.wantLoaded || len(reg.pendingFaces) != step.wantPending {
			t.Errorf("after %U: loaded %d, pending %d; want %d, %d", step.ch,
				len(reg.fallbacks), len(reg.pendingFaces), step.wantLoaded, step.wantPending)
		}
	}
}

func TestResolveFallbackMissLoadsNothing(t *testing.T) {
	path := writeFont(t, "faces.ttc", buildTTC(
		collectionFace(t, 400, 0x4e00),
		collectionFace(t, 400, 0x4e01),
	))
	reg := NewFontRegistry()
	reg.AddFallbackPaths(path)
	primary := reg.resolve("sans-serif", 400, false)
	if rec := reg.resolveFallback(0x4e7f, primary, false); rec != nil {
		t.Fatalf("resolveFallback of a missing rune = %v, want nil", rec)
	}
	if len(reg.fallbacks) != 0 || len(reg.pendingFaces) != 2 || len(reg.pendingFallback) != 0 {
		t.Errorf("loaded %d, pending faces %d, pending files %d; want 0, 2, 0",
			len(reg.fallbacks), len(reg.pendingFaces), len(reg.pendingFallback))
	}
}

func TestResolveFallbackKeepsFileOrder(t *testing.T) {
	first := writeFont(t, "first.ttf", ot.WriteTTF(collectionFace(t, 400, 0x4e00, 0x4e01)))
	second := writeFont(t, "second.ttf", ot.WriteTTF(collectionFace(t, 400, 0x4e01, 0x4e02)))
	reg := NewFontRegistry()
	reg.AddFallbackPaths(first, second)
	primary := reg.resolve("sans-serif", 400, false)

	rec := reg.resolveFallback(0x4e01, primary, false)
	if rec == nil || rec.origin.path != first {
		t.Fatalf("0x4e01 resolved to %+v, want a face of %q", rec, first)
	}
	if !slices.Equal(reg.pendingFallback, []string{second}) {
		t.Errorf("pendingFallback = %v, want the second file untouched", reg.pendingFallback)
	}
	rec = reg.resolveFallback(0x4e02, primary, false)
	if rec == nil || rec.origin.path != second {
		t.Fatalf("0x4e02 resolved to %+v, want a face of %q", rec, second)
	}
}

func TestResolveFallbackPrefersRegularWeightWithinFile(t *testing.T) {
	path := writeFont(t, "weights.ttc", buildTTC(
		collectionFace(t, 700, 0x4e00),
		collectionFace(t, 400, 0x4e00),
	))
	reg := NewFontRegistry()
	reg.AddFallbackPaths(path)
	primary := reg.resolve("sans-serif", 400, false)
	rec := reg.resolveFallback(0x4e00, primary, false)
	if rec == nil || rec.origin.faceIndex != 1 {
		t.Fatalf("resolveFallback = %+v, want face 1 (weight 400)", rec)
	}
}
