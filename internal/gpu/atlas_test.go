package gpu

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
)

func TestAtlasPacking(t *testing.T) {
	atlas := NewAtlas(8)
	for _, tc := range []struct {
		name       string
		format     TextureFormat
		key        AtlasKey
		w, h       int
		page, x, y uint16
	}{
		{"first glyph", FormatR8, GlyphAtlasKey(1, 0, 0), 3, 4, 0, 0, 0},
		{"different format", FormatRGBA8, ImageAtlasKey(1), 8, 8, 1, 0, 0},
		{"horizontal gutter", FormatR8, GlyphAtlasKey(1, 1, 0), 4, 2, 0, 4, 0},
		{"new shelf below tallest glyph", FormatR8, GlyphAtlasKey(1, 2, 0), 8, 3, 0, 0, 5},
		{"overflow page", FormatR8, GlyphAtlasKey(1, 3, 0), 1, 1, 2, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pixels := make([]byte, tc.w*tc.h*tc.format.BytesPerPixel())
			pixels[0] = 127
			region, err := atlas.Insert(tc.key, tc.format, tc.w, tc.h, pixels)
			if err != nil {
				t.Fatal(err)
			}
			uv := rect(float32(tc.x)/8, float32(tc.y)/8, float32(tc.w)/8, float32(tc.h)/8)
			want := AtlasRegion{tc.page, tc.format, tc.x, tc.y, uint16(tc.w), uint16(tc.h), uv}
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

func TestAtlasRejectsInvalidEntries(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		format               TextureFormat
		width, height, bytes int
	}{
		{"empty width", FormatR8, 0, 1, 0}, {"negative height", FormatR8, 1, -1, 0}, {"too wide", FormatR8, 5, 1, 5}, {"too tall", FormatR8, 1, 5, 5}, {"short rgba", FormatRGBA8, 1, 1, 3}, {"long mask", FormatR8, 1, 1, 2}, {"unknown format", TextureFormat(99), 1, 1, 0},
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
	region, err := atlas.InsertGlyph(visibleKey, FormatR8, 3, 2, bearing, pixels)
	if err != nil {
		t.Fatalf("InsertGlyph visible: %v", err)
	}
	if region.Width != 3 || region.Height != 2 || region.Format != FormatR8 {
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
	dupRegion, err := atlas.InsertGlyph(visibleKey, FormatR8, 3, 2, geom.Point{X: 99, Y: 99}, []byte{1, 2, 3, 4, 5, 6})
	if err != nil || dupRegion != region {
		t.Fatalf("duplicate InsertGlyph = (%+v, %v), want (%+v, nil)", dupRegion, err, region)
	}
	if len(atlas.PendingUploads()) != 1 {
		t.Fatalf("duplicate InsertGlyph created extra upload: got %d", len(atlas.PendingUploads()))
	}
	if _, gotBearing, ok = atlas.LookupGlyph(visibleKey); !ok || gotBearing != bearing {
		t.Fatalf("duplicate InsertGlyph overwrote bearing: got (%+v, %v)", gotBearing, ok)
	}

	// Invisible glyph (e.g. space): caches empty AtlasRegion{} and bearing with no upload.
	spaceKey := GlyphAtlasKey(1, 32, 0)
	spaceBearing := geom.Point{X: 0, Y: 0}
	spaceRegion, err := atlas.InsertGlyph(spaceKey, FormatR8, 0, 0, spaceBearing, nil)
	if err != nil {
		t.Fatalf("InsertGlyph invisible: %v", err)
	}
	if spaceRegion != (AtlasRegion{}) {
		t.Fatalf("invisible glyph region = %+v, want zero AtlasRegion", spaceRegion)
	}
	if len(atlas.PendingUploads()) != 1 || atlas.PageCount() != 1 {
		t.Fatalf("invisible glyph caused upload or page allocation: uploads=%d pages=%d", len(atlas.PendingUploads()), atlas.PageCount())
	}

	gotSpace, gotSpaceBearing, ok := atlas.LookupGlyph(spaceKey)
	if !ok || gotSpace != (AtlasRegion{}) || gotSpaceBearing != spaceBearing {
		t.Fatalf("LookupGlyph invisible = (%+v, %+v, %v), want empty true", gotSpace, gotSpaceBearing, ok)
	}

	// Deduplicating invisible glyph also produces no uploads.
	dupSpace, err := atlas.InsertGlyph(spaceKey, FormatR8, 0, -1, geom.Point{X: 5, Y: 5}, nil)
	if err != nil || dupSpace != (AtlasRegion{}) || len(atlas.PendingUploads()) != 1 {
		t.Fatalf("duplicate invisible InsertGlyph = (%+v, %v), uploads=%d", dupSpace, err, len(atlas.PendingUploads()))
	}

	// Error on invalid dimensions when width > pageSize does not record bearing.
	invalidKey := GlyphAtlasKey(1, 99, 0)
	if _, err := atlas.InsertGlyph(invalidKey, FormatR8, 32, 2, geom.Point{X: 1, Y: 2}, make([]byte, 64)); err == nil {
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
