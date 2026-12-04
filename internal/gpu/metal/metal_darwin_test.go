//go:build darwin

package metal

import (
	"bytes"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func BenchmarkOffscreenRender(b *testing.B) {
	driver, err := NewOffscreenDriver(200, 160, 2)
	if errors.Is(err, ErrNoMetalDevice) {
		b.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := driver.Close(); err != nil {
			b.Error(err)
		}
	})

	uploads := []gpu.AtlasUpload{
		{Page: 2, Format: gpu.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: gpu.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: gpu.FormatRGBA8, Pixels: []byte{255, 255, 255, 255}},
	}
	for i := range uploads {
		uploads[i].PageWidth, uploads[i].PageHeight = 1, 1
		uploads[i].Width, uploads[i].Height = 1, 1
	}
	if err := driver.UploadAtlas(uploads); err != nil {
		b.Fatal(err)
	}
	scene := mixedScene()
	if err := driver.Render(scene); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if err := driver.Render(scene); err != nil {
			b.Fatal(err)
		}
	}
}

func TestOffscreenScene(t *testing.T) {
	const width, height = 128, 128
	d, err := NewOffscreenDriver(width, height, 2)
	if errors.Is(err, ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	atlas := gpu.NewAtlas(16)
	glyph, err := atlas.Insert(gpu.GlyphAtlasKey(1, 2, 3), gpu.FormatR8, 2, 2, bytes.Repeat([]byte{128}, 4))
	if err != nil {
		t.Fatal(err)
	}
	image, err := atlas.Insert(gpu.ImageAtlasKey(1), gpu.FormatRGBA8, 2, 2, bytes.Repeat([]byte{190, 120, 60, 255}, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UploadAtlas(atlas.DrainUploads()); err != nil {
		t.Fatal(err)
	}
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 64, Height: 64}, 2)
	s.SetClearColor(gpu.RGBA8(20, 40, 60, 255))
	box := bounds(6, 6, 20, 18)
	white := gpu.RGBA8(255, 255, 255, 255)
	s.DrawShadow(gpu.Shadow{Bounds: box, Offset: geom.Point{X: 3, Y: 3}, BlurRadius: 2, SpreadRadius: 1, CornerRadii: gpu.UniformRadii(3), Color: gpu.RGBA8(0, 0, 0, 255)})
	s.DrawQuad(gpu.Quad{Bounds: box, Background: gpu.RGBA8(30, 210, 90, 255), BorderColor: white, BorderWidths: gpu.UniformBorder(2), CornerRadii: gpu.UniformRadii(3)})
	s.PushClip(bounds(40, 6, 12, 12), gpu.UniformRadii(4))
	s.DrawQuad(gpu.Quad{Bounds: bounds(32, 0, 30, 30), Background: white})
	s.PopClip()
	s.DrawGlyphs(gpu.GlyphInstance{Bounds: bounds(6, 40, 12, 12), Region: glyph, Color: white})
	s.DrawImage(gpu.ImageQuad{Bounds: bounds(32, 40, 12, 12), Region: image, Tint: white, Opacity: 1})
	if err := d.Render(s); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, width*height*4)
	if err := d.ReadRGBA(pixels); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		name string
		x, y int
		rgba [4]byte
	}{
		{"clear", 1, 1, [4]byte{20, 40, 60, 255}},
		{"fill", 30, 30, [4]byte{30, 210, 90, 255}},
		{"border", 14, 30, [4]byte{255, 255, 255, 255}},
		{"outside clip", 76, 20, [4]byte{20, 40, 60, 255}},
		{"clip corner", 80, 12, [4]byte{20, 40, 60, 255}},
		{"inside clip", 90, 20, [4]byte{255, 255, 255, 255}},
		{"glyph", 20, 90, [4]byte{138, 148, 158, 255}},
		{"image", 74, 90, [4]byte{190, 120, 60, 255}},
	} {
		off := (p.y*width + p.x) * 4
		got := [4]byte(pixels[off : off+4])
		if got != p.rgba {
			t.Errorf("%s (%d,%d): got %v, want %v", p.name, p.x, p.y, got, p.rgba)
		}
	}
	tail := (30*width + 58) * 4
	if red := pixels[tail]; red < 4 || red > 6 {
		t.Errorf("shadow at 0.75 sigma inside the projected edge: red = %d, want 5 ± 1", red)
	}
}
