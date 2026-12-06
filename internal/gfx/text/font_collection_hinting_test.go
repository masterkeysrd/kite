package text

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

func TestSystemFontRegistryStartsUnparsed(t *testing.T) {
	r := NewSystemFontRegistry()
	if got, want := len(r.records), len(NewFontRegistry().records); got != want {
		t.Fatalf("initial face count = %d, want only the %d builtins", got, want)
	}
	sans, mono := systemFontPaths()
	for family, paths := range map[string][]string{"sans-serif": sans, "monospace": mono} {
		if !slices.Equal(r.pending[family], paths) {
			t.Errorf("%s pending paths = %v, want %v", family, r.pending[family], paths)
		}
	}
}

func TestLazySystemFontPrecedence(t *testing.T) {
	dir := t.TempDir()
	first, later := filepath.Join(dir, "first.ttc"), filepath.Join(dir, "later.ttc")
	for path, data := range map[string][]byte{
		first: makeHintingTestTTC(goregular.TTF, gomono.TTF),
		later: makeHintingTestTTC(goregular.TTF, gobold.TTF, goitalic.TTF),
	} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := NewFontRegistry()
	r.pending = map[string][]string{"sans-serif": {first, later}}
	register := func(weight style.FontWeight) FontID {
		id, err := r.RegisterTTF("Go", weight, false, goregular.TTF)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	bold := register(700)
	version := RegistryVersion(r)
	if got := r.resolve("", 700, false); got.id != bold || len(r.pending["sans-serif"]) != 2 {
		t.Fatal("exact user override should leave both paths pending")
	}
	regular := r.resolve("Go Regular", 0, false)
	if !regular.font.IsMonospace() || !slices.Equal(r.pending["sans-serif"], []string{later}) {
		t.Fatal("expected last matching TTC face without loading the later path")
	}
	if got := r.resolve("", 400, true); !got.italic || slices.Contains(r.builtins["sans-serif"], got) || len(r.pending["sans-serif"]) != 0 {
		t.Fatal("italic request should discover the later face")
	}
	if r.resolve("", 400, false) != regular || r.resolve("", 700, false).id != bold || RegistryVersion(r) != version {
		t.Fatal("discovery changed previous winners or the registry version")
	}
	if latest := register(400); r.resolve("", 400, false).id != latest {
		t.Fatal("registration after discovery should win the tie")
	}
}

func TestLazySystemFontFallback(t *testing.T) {
	r := NewFontRegistry()
	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid.ttf")
	if err := os.WriteFile(invalid, []byte("not a font"), 0600); err != nil {
		t.Fatal(err)
	}
	builtin := r.resolve("sans-serif", 400, false)
	r.pending = map[string][]string{"sans-serif": {filepath.Join(dir, "missing.ttf"), invalid}}
	if r.resolve("unknown family", 400, false) != builtin || len(r.pending["sans-serif"]) != 2 {
		t.Fatal("unknown family should use the builtin without discovering system fonts")
	}
	if r.resolve("", 400, false) != builtin || len(r.pending["sans-serif"]) != 0 {
		t.Fatal("missing and invalid paths should be exhausted before builtin fallback")
	}
}

func TestRegisterTTCCollectionHinting(t *testing.T) {
	withGoRasterizer(t)
	const family = "collection hinting fixture"
	registry := NewFontRegistry()
	data := makeHintingTestTTC(goregular.TTF, gobold.TTF)
	ids, err := registry.RegisterTTC(family, data)
	if err != nil || len(ids) != 2 {
		t.Fatalf("RegisterTTC returned IDs %v, error %v; want two faces", ids, err)
	}
	clear(data)

	var bitmaps [2]GlyphBitmap
	for i, test := range []struct {
		name   string
		weight style.FontWeight
		ttf    []byte
	}{
		{"regular", style.FontWeightNormal, goregular.TTF},
		{"bold", style.FontWeightSemiBold, gobold.TTF},
	} {
		t.Run(test.name, func(t *testing.T) {
			if resolved, _ := registry.ResolveFace(family, test.weight, false); resolved != ids[i] {
				t.Fatalf("resolved font ID %d, want collection face %d", resolved, ids[i])
			}
			standalone, err := registry.RegisterTTF("standalone hinting fixture", test.weight, false, test.ttf)
			if err != nil {
				t.Fatal(err)
			}
			bitmaps[i] = rasterizeCollectionTestH(t, registry, ids[i])
			if want := rasterizeCollectionTestH(t, registry, standalone); !reflect.DeepEqual(bitmaps[i], want) {
				t.Fatal("collection and matching standalone bitmaps differ")
			}
		})
	}
	if reflect.DeepEqual(bitmaps[0], bitmaps[1]) {
		t.Error("regular and bold faces produced identical bitmaps")
	}
}

func TestRegisterTTCStandaloneHinting(t *testing.T) {
	withGoRasterizer(t)
	const family = "non-collection hinting fixture"
	registry := NewFontRegistry()
	data := bytes.Clone(goregular.TTF)
	ids, err := registry.RegisterTTC(family, data)
	if err != nil || len(ids) != 1 {
		t.Fatalf("RegisterTTC on a TTF returned IDs %v, error %v; want one face", ids, err)
	}
	clear(data)

	standalone, err := registry.RegisterTTF("standalone hinting fixture", style.FontWeightNormal, false, goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	got := rasterizeCollectionTestH(t, registry, ids[0])
	if want := rasterizeCollectionTestH(t, registry, standalone); !reflect.DeepEqual(got, want) {
		t.Error("standalone TTF produced different bitmaps through RegisterTTC and RegisterTTF")
	}
}

func rasterizeCollectionTestH(t *testing.T, registry *FontRegistry, id FontID) GlyphBitmap {
	t.Helper()
	const ppem = 13
	record := registry.lookup(id)
	if record == nil {
		t.Fatalf("font ID %d was not registered", id)
	}
	glyph, ok := record.newFace(ppem).NominalGlyph('H')
	if !ok {
		t.Fatal("missing glyph for H")
	}
	got, ok := RasterizeGlyph(registry, id, uint16(glyph), ppem, ppem, 0)
	if !ok || len(got.Pixels) == 0 {
		t.Fatal("failed to rasterize H")
	}
	hinted := record.hintedFont()
	if hinted == nil {
		t.Fatal("registered TrueType face was not eligible for hinting")
	}
	if want, ok := hinted.rasterize(uint16(glyph), ppem, 0); !ok || !reflect.DeepEqual(got, want) {
		t.Fatal("RasterizeGlyph did not produce the hinted bitmap for H")
	}
	return got
}

func makeHintingTestTTC(faces ...[]byte) []byte {
	order := binary.BigEndian
	data := make([]byte, 12+4*len(faces))
	copy(data, "ttcf")
	order.PutUint32(data[4:], 0x00010000)
	order.PutUint32(data[8:], uint32(len(faces)))
	for i, face := range faces {
		data = append(data, make([]byte, (4-len(data)%4)%4)...)
		base := len(data)
		order.PutUint32(data[12+4*i:], uint32(base))
		data = append(data, face...)
		for table := range int(order.Uint16(face[4:])) {
			offset := 12 + 16*table + 8
			order.PutUint32(data[base+offset:], uint32(base)+order.Uint32(face[offset:]))
		}
	}
	return data
}
