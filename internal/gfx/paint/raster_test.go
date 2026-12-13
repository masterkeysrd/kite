package paint

import (
	"bytes"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestRasterCacheGlyphBearings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		glyph uint32
		first raster
	}{
		{"visible", 42, raster{
			bearing: geom.Point{X: 1.5, Y: 9.25},
			data: backend.TextureData{
				Width: 3, Height: 2, Pixels: []byte{10, 20, 30, 40, 50, 60},
			},
		}},
		{"space", 32, raster{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cache RasterCache
			id := backend.GlyphTextureID(1, tc.glyph, 0)
			cache.get(id, func() raster { return tc.first })
			got := cache.get(id, func() raster { return raster{bearing: geom.Point{X: 99}} })
			if got.bearing != tc.first.bearing ||
				!bytes.Equal(got.data.Pixels, tc.first.data.Pixels) {
				t.Fatalf("duplicate changed raster: %+v", got)
			}
			var fresh RasterCache
			if _, ok := fresh.entries[id]; ok {
				t.Fatal("new cache retained glyph bearing")
			}
		})
	}
}

func TestRasterCacheConcurrentFirstUse(t *testing.T) {
	var cache RasterCache
	for _, tc := range []struct {
		name string
		id   backend.TextureID
		want raster
	}{
		{"image", backend.ImageTextureID(3), raster{data: backend.TextureData{
			Format: backend.FormatRGBA8, Width: 1, Height: 1, Pixels: []byte{3, 7, 11, 255},
		}}},
		{"glyph", backend.GlyphTextureID(3, 0, 0), raster{
			data:    backend.TextureData{Width: 2, Height: 1, Pixels: []byte{0, 255}},
			bearing: geom.Point{X: -1, Y: 2},
		}},
		{"empty glyph", backend.GlyphTextureID(3, 1, 0), raster{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			var wg sync.WaitGroup
			for range 16 {
				wg.Go(func() {
					r := cache.get(tc.id, func() raster {
						calls.Add(1)
						return tc.want
					})
					d, want := r.data, tc.want.data
					if r.bearing != tc.want.bearing || d.Format != want.Format ||
						d.Width != want.Width || d.Height != want.Height || !bytes.Equal(d.Pixels, want.Pixels) {
						t.Errorf("raster = %+v, want %+v", r, tc.want)
					}
				})
			}
			wg.Wait()
			if got := calls.Load(); got != 1 {
				t.Errorf("rasterized %d times, want once", got)
			}
		})
	}
}
