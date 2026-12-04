package gpu

import "testing"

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
