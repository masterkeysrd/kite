package gpu

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func rect(x, y, w, h float32) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
}

func TestDeviceAtlasDefinitions(t *testing.T) {
	id := backend.GlyphTextureID(1, 2, 3)
	for _, tc := range []struct {
		name     string
		separate bool
	}{
		{"shared device", false},
		{"separate devices", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := NewDeviceAtlas(8)
			b := a
			if tc.separate {
				b = NewDeviceAtlas(8)
			}
			list := backend.NewDisplayList()
			for _, device := range []*DeviceAtlas{a, b} {
				list.Reset()
				list.DefineTexture(id, backend.TextureData{
					Format: backend.FormatR8, Width: 1, Height: 1, Pixels: []byte{42},
				})
				device.Apply(list)
			}
			list.Reset()
			list.DefineTexture(id, backend.TextureData{
				Format: backend.FormatR8, Width: 1, Height: 1, Pixels: []byte{255},
			})
			for i, device := range []*DeviceAtlas{a, b} {
				if _, ok := device.Resolve(id); !ok {
					t.Fatalf("device %d did not place texture", i)
				}
				want := 1
				if i == 1 && !tc.separate {
					want = 0
				}
				if len(device.uploads) != want {
					t.Fatalf("device %d: got %d uploads, want %d", i, len(device.uploads), want)
				}
				if want != 0 && !slices.Equal(device.uploads[0].Pixels, []byte{42}) {
					t.Fatal("atlas did not retain its own pixels")
				}
				if err := device.Upload(NopDriver{}); err != nil || len(device.uploads) != 0 {
					t.Fatalf("upload: %v, %d outstanding", err, len(device.uploads))
				}
			}
		})
	}
}

func TestAtlasPacking(t *testing.T) {
	atlas := NewAtlas(8)
	for _, tc := range []struct {
		name       string
		format     backend.TextureFormat
		key        AtlasKey
		w, h       int
		page, x, y uint16
	}{
		{"first glyph", backend.FormatR8, GlyphAtlasKey(1, 0, 0), 3, 4, 0, 0, 0},
		{"different format", backend.FormatRGBA8, ImageAtlasKey(1), 8, 8, 1, 0, 0},
		{"horizontal gutter", backend.FormatR8, GlyphAtlasKey(1, 1, 0), 4, 2, 0, 4, 0},
		{"new shelf below tallest glyph", backend.FormatR8, GlyphAtlasKey(1, 2, 0), 8, 3, 0, 0, 5},
		{"overflow page", backend.FormatR8, GlyphAtlasKey(1, 3, 0), 1, 1, 2, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pixels := make([]byte, tc.w*tc.h*tc.format.BytesPerPixel())
			pixels[0] = 127
			region, err := atlas.Insert(tc.key, tc.format, tc.w, tc.h, pixels)
			if err != nil {
				t.Fatal(err)
			}
			uv := rect(float32(tc.x)/8, float32(tc.y)/8, float32(tc.w)/8, float32(tc.h)/8)
			want := backend.TextureRegion{
				Page: tc.page, Format: tc.format, X: tc.x, Y: tc.y,
				Width: uint16(tc.w), Height: uint16(tc.h), UV: uv,
			}
			if region != want {
				t.Fatalf("region = %+v, want %+v", region, want)
			}
			pixels[0] = 0
			uploads := atlas.PendingUploads()
			last := uploads[len(uploads)-1]
			if last.Pixels[0] != 127 || last.PageWidth != 8 || last.PageHeight != 8 || last.Format != tc.format || last.Page != tc.page || last.X != tc.x || last.Y != tc.y {
				t.Fatalf("unexpected upload: %+v", last)
			}
			cached, err := atlas.Insert(tc.key, tc.format, 0, 0, nil)
			if err != nil || cached != region || len(uploads) != len(atlas.PendingUploads()) {
				t.Fatal("duplicate key was not deduplicated")
			}
		})
	}
	if atlas.PageCount() != 3 {
		t.Fatalf("pages = %d, want 3", atlas.PageCount())
	}
	uploads := atlas.DrainUploads()
	if len(uploads) != 5 || len(atlas.PendingUploads()) != 0 {
		t.Fatal("drain did not transfer all pending uploads")
	}
	atlas.Reset()
	if atlas.PageCount() != 0 || uploads[0].Pixels[0] != 127 {
		t.Fatal("reset retained pages or changed drained data")
	}
	if _, ok := atlas.Lookup(ImageAtlasKey(1)); ok {
		t.Fatal("reset retained cached region")
	}
}

func TestAtlasPagesGrowPerFormat(t *testing.T) {
	type insert struct {
		format backend.TextureFormat
		w, h   int
	}
	tests := []struct {
		name    string
		max     int
		inserts []insert
		want    []uint16 // PageWidth of each upload, in order
		pages   []uint16 // page index of each upload, in order
	}{
		{
			name:    "first page is small",
			max:     2048,
			inserts: []insert{{backend.FormatRGBA8, 16, 16}},
			want:    []uint16{512},
			pages:   []uint16{0},
		},
		{
			name: "later pages double up to the maximum",
			max:  2048,
			inserts: []insert{
				{backend.FormatR8, 512, 512},
				{backend.FormatR8, 512, 512},
				{backend.FormatR8, 8, 8},
				{backend.FormatR8, 2000, 2000},
				{backend.FormatR8, 2000, 2000},
			},
			want:  []uint16{512, 1024, 1024, 2048, 2048},
			pages: []uint16{0, 1, 1, 2, 3},
		},
		{
			name:    "formats grow independently",
			max:     2048,
			inserts: []insert{{backend.FormatR8, 512, 512}, {backend.FormatR8, 8, 8}, {backend.FormatRGBA8, 8, 8}},
			want:    []uint16{512, 1024, 512},
			pages:   []uint16{0, 1, 2},
		},
		{
			name:    "oversized item opens a page that fits it",
			max:     2048,
			inserts: []insert{{backend.FormatRGBA8, 1500, 40}},
			want:    []uint16{2048},
			pages:   []uint16{0},
		},
		{
			name:    "maximum below the first page size",
			max:     256,
			inserts: []insert{{backend.FormatR8, 10, 10}},
			want:    []uint16{256},
			pages:   []uint16{0},
		},
		{
			name:    "non power of two maximum caps growth",
			max:     1500,
			inserts: []insert{{backend.FormatR8, 512, 512}, {backend.FormatR8, 1024, 1024}, {backend.FormatR8, 1400, 10}},
			want:    []uint16{512, 1024, 1500},
			pages:   []uint16{0, 1, 2},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			atlas := NewAtlas(tc.max)
			for i, in := range tc.inserts {
				pixels := make([]byte, in.w*in.h*in.format.BytesPerPixel())
				region, err := atlas.Insert(ImageAtlasKey(uint64(i)), in.format, in.w, in.h, pixels)
				if err != nil {
					t.Fatalf("insert %d: %v", i, err)
				}
				size := float32(tc.want[i])
				if region.Page != tc.pages[i] || region.UV.Size.Width != float32(in.w)/size {
					t.Fatalf("insert %d: page %d uv width %v, want page %d uv width %v",
						i, region.Page, region.UV.Size.Width, tc.pages[i], float32(in.w)/size)
				}
			}
			uploads := atlas.PendingUploads()
			for i, u := range uploads {
				if u.PageWidth != tc.want[i] || u.PageHeight != tc.want[i] {
					t.Errorf("upload %d: page %dx%d, want %d", i, u.PageWidth, u.PageHeight, tc.want[i])
				}
				if int(u.X)+int(u.Width) > int(u.PageWidth) || int(u.Y)+int(u.Height) > int(u.PageHeight) {
					t.Errorf("upload %d lies outside its page: %+v", i, u)
				}
			}
		})
	}
}

func BenchmarkAtlasInsertGlyphs(b *testing.B) {
	pixels := make([]byte, 12*16)
	b.ReportAllocs()
	for b.Loop() {
		atlas := NewAtlas(2048)
		for i := range 4096 {
			key := GlyphAtlasKey(1, uint32(i), 0)
			if _, err := atlas.Insert(key, backend.FormatR8, 12, 16, pixels); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func TestAtlasRejectsInvalidEntries(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		format               backend.TextureFormat
		width, height, bytes int
	}{
		{"empty width", backend.FormatR8, 0, 1, 0}, {"negative height", backend.FormatR8, 1, -1, 0}, {"too wide", backend.FormatR8, 5, 1, 5}, {"too tall", backend.FormatR8, 1, 5, 5}, {"short rgba", backend.FormatRGBA8, 1, 1, 3}, {"long mask", backend.FormatR8, 1, 1, 2}, {"unknown format", backend.TextureFormat(99), 1, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			atlas := NewAtlas(4)
			_, err := atlas.Insert(ImageAtlasKey(1), tc.format, tc.width, tc.height, make([]byte, tc.bytes))
			if err == nil || atlas.PageCount() != 0 || len(atlas.PendingUploads()) != 0 {
				t.Fatal("invalid insertion did not fail atomically")
			}
		})
	}
}

func TestAtlasGlyphLookupAndInsert(t *testing.T) {
	atlas := NewAtlas(16)

	visibleKey := GlyphAtlasKey(1, 42, 0)
	if _, _, ok := atlas.LookupGlyph(visibleKey); ok {
		t.Fatal("expected LookupGlyph miss before insert")
	}

	bearing := geom.Point{X: 1.5, Y: 9.25}
	pixels := []byte{10, 20, 30, 40, 50, 60}
	region, err := atlas.InsertGlyph(visibleKey, backend.FormatR8, 3, 2, bearing, pixels)
	if err != nil {
		t.Fatalf("InsertGlyph visible: %v", err)
	}
	if region.Width != 3 || region.Height != 2 || region.Format != backend.FormatR8 {
		t.Fatalf("unexpected visible region: %+v", region)
	}
	if len(atlas.PendingUploads()) != 1 {
		t.Fatalf("pending uploads = %d, want 1", len(atlas.PendingUploads()))
	}

	gotRegion, gotBearing, ok := atlas.LookupGlyph(visibleKey)
	if !ok || gotRegion != region || gotBearing != bearing {
		t.Fatalf("LookupGlyph = (%+v, %+v, %v), want (%+v, %+v, true)", gotRegion, gotBearing, ok, region, bearing)
	}

	// Deduplication across callers: second InsertGlyph returns cached region with 0 new uploads.
	dupRegion, err := atlas.InsertGlyph(visibleKey, backend.FormatR8, 3, 2, geom.Point{X: 99, Y: 99}, []byte{1, 2, 3, 4, 5, 6})
	if err != nil || dupRegion != region {
		t.Fatalf("duplicate InsertGlyph = (%+v, %v), want (%+v, nil)", dupRegion, err, region)
	}
	if len(atlas.PendingUploads()) != 1 {
		t.Fatalf("duplicate InsertGlyph created extra upload: got %d", len(atlas.PendingUploads()))
	}
	if _, gotBearing, ok = atlas.LookupGlyph(visibleKey); !ok || gotBearing != bearing {
		t.Fatalf("duplicate InsertGlyph overwrote bearing: got (%+v, %v)", gotBearing, ok)
	}

	// Invisible glyph (e.g. space): caches empty backend.TextureRegion{} and bearing with no upload.
	spaceKey := GlyphAtlasKey(1, 32, 0)
	spaceBearing := geom.Point{X: 0, Y: 0}
	spaceRegion, err := atlas.InsertGlyph(spaceKey, backend.FormatR8, 0, 0, spaceBearing, nil)
	if err != nil {
		t.Fatalf("InsertGlyph invisible: %v", err)
	}
	if spaceRegion != (backend.TextureRegion{}) {
		t.Fatalf("invisible glyph region = %+v, want zero backend.TextureRegion", spaceRegion)
	}
	if len(atlas.PendingUploads()) != 1 || atlas.PageCount() != 1 {
		t.Fatalf("invisible glyph caused upload or page allocation: uploads=%d pages=%d", len(atlas.PendingUploads()), atlas.PageCount())
	}

	gotSpace, gotSpaceBearing, ok := atlas.LookupGlyph(spaceKey)
	if !ok || gotSpace != (backend.TextureRegion{}) || gotSpaceBearing != spaceBearing {
		t.Fatalf("LookupGlyph invisible = (%+v, %+v, %v), want empty true", gotSpace, gotSpaceBearing, ok)
	}

	// Deduplicating invisible glyph also produces no uploads.
	dupSpace, err := atlas.InsertGlyph(spaceKey, backend.FormatR8, 0, -1, geom.Point{X: 5, Y: 5}, nil)
	if err != nil || dupSpace != (backend.TextureRegion{}) || len(atlas.PendingUploads()) != 1 {
		t.Fatalf("duplicate invisible InsertGlyph = (%+v, %v), uploads=%d", dupSpace, err, len(atlas.PendingUploads()))
	}

	// Error on invalid dimensions when width > pageSize does not record bearing.
	invalidKey := GlyphAtlasKey(1, 99, 0)
	if _, err := atlas.InsertGlyph(invalidKey, backend.FormatR8, 32, 2, geom.Point{X: 1, Y: 2}, make([]byte, 64)); err == nil {
		t.Fatal("expected error for oversized glyph")
	}
	if _, _, ok := atlas.LookupGlyph(invalidKey); ok {
		t.Fatal("failed InsertGlyph must not cache key")
	}

	// Reset clears regions, bearings, pages, and uploads.
	atlas.Reset()
	if _, _, ok := atlas.LookupGlyph(visibleKey); ok {
		t.Fatal("Reset retained visible glyph")
	}
	if _, _, ok := atlas.LookupGlyph(spaceKey); ok {
		t.Fatal("Reset retained invisible glyph")
	}
}
