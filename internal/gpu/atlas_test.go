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

type pageRecorder struct {
	NopDriver
	writes []Upload
}

var _ Driver = (*pageRecorder)(nil)

func (r *pageRecorder) UploadAtlas(_ *DeviceAtlas, writes []Upload) error {
	r.writes = slices.Clone(writes)
	return nil
}

func TestAtlasPacking(t *testing.T) {
	atlas := NewDeviceAtlas(8)
	for _, tc := range []struct {
		name       string
		format     backend.TextureFormat
		key        backend.TextureID
		w, h       int
		page, x, y uint16
	}{
		{"first glyph", backend.FormatR8, backend.GlyphTextureID(1, 0, 0), 3, 4, 0, 0, 0},
		{"different format", backend.FormatRGBA8, backend.ImageTextureID(1), 8, 8, 1, 0, 0},
		{"horizontal gutter", backend.FormatR8, backend.GlyphTextureID(1, 1, 0), 4, 2, 0, 4, 0},
		{"new shelf below tallest glyph", backend.FormatR8,
			backend.GlyphTextureID(1, 2, 0), 8, 3, 0, 0, 5},
		{"overflow page", backend.FormatR8, backend.GlyphTextureID(1, 3, 0), 1, 1, 2, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pixels := make([]byte, tc.w*tc.h*tc.format.BytesPerPixel())
			pixels[0] = 127
			region, err := atlas.insert(tc.key, backend.TextureData{
				Format: tc.format, Width: tc.w, Height: tc.h, Pixels: pixels,
			})
			if err != nil {
				t.Fatal(err)
			}
			uv := rect(float32(tc.x)/8, float32(tc.y)/8, float32(tc.w)/8, float32(tc.h)/8)
			want := Region{
				Page: tc.page, Format: tc.format, X: tc.x, Y: tc.y,
				Width: uint16(tc.w), Height: uint16(tc.h), UV: uv,
			}
			if region != want {
				t.Fatalf("region = %+v, want %+v", region, want)
			}
			pixels[0] = 0
			n := len(atlas.uploads)
			if n == 0 {
				t.Fatal("missing upload")
			}
			last := atlas.uploads[n-1]
			if len(last.Pixels) == 0 || last.Pixels[0] != 127 || last.PageWidth != 8 ||
				last.PageHeight != 8 || last.Format != tc.format || last.Page != tc.page ||
				last.X != tc.x || last.Y != tc.y {
				t.Fatalf("unexpected upload: %+v", last)
			}
			cached, err := atlas.insert(tc.key, backend.TextureData{})
			if err != nil || cached != region || n != len(atlas.uploads) {
				t.Fatal("duplicate key was not deduplicated")
			}
		})
	}
	if len(atlas.pages) != 3 {
		t.Fatalf("pages = %d, want 3", len(atlas.pages))
	}
	var driver pageRecorder
	if err := atlas.Upload(&driver); err != nil {
		t.Fatal(err)
	}
	if len(driver.writes) != 5 || len(atlas.uploads) != 0 {
		t.Fatal("device did not receive all pending uploads")
	}
	atlas = NewDeviceAtlas(8)
	pixels := driver.writes[0].Pixels
	if len(atlas.pages) != 0 || len(pixels) == 0 || pixels[0] != 127 {
		t.Fatal("fresh device retained pages or changed uploaded data")
	}
	if _, ok := atlas.Resolve(backend.ImageTextureID(1)); ok {
		t.Fatal("fresh device retained cached region")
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
		want    []uint16
		pages   []uint16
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
			name: "formats grow independently",
			max:  2048,
			inserts: []insert{
				{backend.FormatR8, 512, 512}, {backend.FormatR8, 8, 8}, {backend.FormatRGBA8, 8, 8},
			},
			want:  []uint16{512, 1024, 512},
			pages: []uint16{0, 1, 2},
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
			name: "non power of two maximum caps growth",
			max:  1500,
			inserts: []insert{
				{backend.FormatR8, 512, 512},
				{backend.FormatR8, 1024, 1024},
				{backend.FormatR8, 1400, 10},
			},
			want:  []uint16{512, 1024, 1500},
			pages: []uint16{0, 1, 2},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			atlas := NewDeviceAtlas(tc.max)
			for i, in := range tc.inserts {
				pixels := make([]byte, in.w*in.h*in.format.BytesPerPixel())
				region, err := atlas.insert(backend.ImageTextureID(uint64(i)), backend.TextureData{
					Format: in.format, Width: in.w, Height: in.h, Pixels: pixels,
				})
				if err != nil {
					t.Fatalf("insert %d: %v", i, err)
				}
				size := float32(tc.want[i])
				if region.Page != tc.pages[i] || region.UV.Size.Width != float32(in.w)/size {
					t.Fatalf("insert %d: page %d uv width %v, want page %d uv width %v",
						i, region.Page, region.UV.Size.Width, tc.pages[i], float32(in.w)/size)
				}
			}
			if len(atlas.uploads) != len(tc.want) {
				t.Fatalf("got %d uploads, want %d", len(atlas.uploads), len(tc.want))
			}
			for i, u := range atlas.uploads {
				if u.PageWidth != tc.want[i] || u.PageHeight != tc.want[i] {
					t.Errorf("upload %d: page %dx%d, want %d",
						i, u.PageWidth, u.PageHeight, tc.want[i])
				}
				if int(u.X)+int(u.Width) > int(u.PageWidth) ||
					int(u.Y)+int(u.Height) > int(u.PageHeight) {
					t.Errorf("upload %d lies outside its page: %+v", i, u)
				}
			}
		})
	}
}

func BenchmarkAtlasInsertGlyphs(b *testing.B) {
	data := backend.TextureData{Width: 12, Height: 16, Pixels: make([]byte, 12*16)}
	b.ReportAllocs()
	for b.Loop() {
		atlas := NewDeviceAtlas(2048)
		for i := range 4096 {
			key := backend.GlyphTextureID(1, uint32(i), 0)
			if _, err := atlas.insert(key, data); err != nil {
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
		{"empty width", backend.FormatR8, 0, 1, 0},
		{"negative height", backend.FormatR8, 1, -1, 0},
		{"too wide", backend.FormatR8, 5, 1, 5},
		{"too tall", backend.FormatR8, 1, 5, 5},
		{"short rgba", backend.FormatRGBA8, 1, 1, 3},
		{"long mask", backend.FormatR8, 1, 1, 2},
		{"unknown format", backend.TextureFormat(99), 1, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			atlas := NewDeviceAtlas(4)
			_, err := atlas.insert(backend.ImageTextureID(1), backend.TextureData{
				Format: tc.format, Width: tc.width, Height: tc.height,
				Pixels: make([]byte, tc.bytes),
			})
			if err == nil || len(atlas.pages) != 0 || len(atlas.uploads) != 0 {
				t.Fatal("invalid insertion did not fail atomically")
			}
		})
	}
}

func TestAtlasGlyphLookupAndInsert(t *testing.T) {
	atlas := NewDeviceAtlas(16)
	for _, tc := range []struct {
		name  string
		glyph uint32
		data  backend.TextureData
	}{
		{"visible", 42, backend.TextureData{
			Width: 3, Height: 2, Pixels: []byte{10, 20, 30, 40, 50, 60},
		}},
		{"space", 32, backend.TextureData{}},
		{"oversized", 99, backend.TextureData{Width: 32, Height: 2, Pixels: make([]byte, 64)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := backend.GlyphTextureID(1, tc.glyph, 0)
			if _, ok := atlas.Resolve(id); ok {
				t.Fatal("unexpected hit before insert")
			}
			first, err := atlas.insert(id, tc.data)
			visible := tc.glyph == 42
			if (err == nil) != visible {
				t.Fatalf("insert error = %v, visible = %v", err, visible)
			}
			if visible && (first.Width != 3 || first.Height != 2 ||
				first.Format != backend.FormatR8) {
				t.Fatalf("unexpected visible region: %+v", first)
			}
			if !visible && first != (Region{}) {
				t.Fatalf("invalid region: %+v", first)
			}
			duplicate := tc.data
			duplicate.Pixels = make([]byte, len(tc.data.Pixels))
			second, err := atlas.insert(id, duplicate)
			got, ok := atlas.Resolve(id)
			if (err == nil) != visible || second != first || ok != visible || got != first {
				t.Fatalf("duplicate = %+v, %v; lookup = %+v, %v", second, err, got, ok)
			}
			if len(atlas.uploads) != 1 || len(atlas.pages) != 1 ||
				!slices.Equal(atlas.uploads[0].Pixels, []byte{10, 20, 30, 40, 50, 60}) {
				t.Fatal("duplicate or invalid glyph changed device pages or uploads")
			}
			if _, ok := NewDeviceAtlas(16).Resolve(id); ok {
				t.Fatal("fresh device retained glyph")
			}
		})
	}
}
