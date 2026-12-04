package text

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/desktop/style"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func TestRegisterTTCCollectionHinting(t *testing.T) {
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
