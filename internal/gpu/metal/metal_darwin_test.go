//go:build darwin

package metal

import (
	"bytes"
	"errors"
	stdcolor "image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

var (
	bounds     = gputest.Rect
	mixedScene = gputest.MixedScene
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
		{"glyph", 20, 90, [4]byte{161, 169, 177, 255}},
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

func absDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestOffscreenBackdropFilterColorMatrix(t *testing.T) {
	const width, height = 64, 64
	d, err := NewOffscreenDriver(width, height, 1)
	if errors.Is(err, ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	bg := stdcolor.NRGBA{R: 80, G: 140, B: 200, A: 255}
	filters := []struct {
		name string
		mat  blend.Matrix
	}{
		{"brightness", blend.Brightness(0.5)},
		{"contrast", blend.Contrast(1.5)},
		{"grayscale", blend.Grayscale(1)},
		{"saturate", blend.Saturate(1.8)},
		{"invert", blend.Invert(1)},
		{"sepia", blend.Sepia(1)},
		{"hue-rotate", blend.HueRotate(90)},
	}

	pixels := make([]byte, width*height*4)
	for _, tc := range filters {
		t.Run(tc.name, func(t *testing.T) {
			s := gpu.NewScene()
			s.SetViewport(geom.Size{Width: width, Height: height}, 1)
			s.SetClearColor(gpu.RGBA8(bg.R, bg.G, bg.B, bg.A))
			s.DrawBackdropFilter(gpu.BackdropFilterCmd{
				Bounds:      bounds(16, 16, 32, 32),
				CornerRadii: gpu.UniformRadii(6),
				Matrix:      tc.mat,
				HasMatrix:   true,
			})
			if err := d.Render(s); err != nil {
				t.Fatal(err)
			}
			if err := d.ReadRGBA(pixels); err != nil {
				t.Fatal(err)
			}

			// Outside filter box -> unchanged bg.
			outOff := (4*width + 4) * 4
			gotOut := stdcolor.NRGBA{R: pixels[outOff], G: pixels[outOff+1], B: pixels[outOff+2], A: pixels[outOff+3]}
			if gotOut != bg {
				t.Errorf("outside = %v, want %v", gotOut, bg)
			}

			// Rounded corner outside mask (16,16) -> unchanged bg.
			cornerOff := (16*width + 16) * 4
			gotCorner := stdcolor.NRGBA{R: pixels[cornerOff], G: pixels[cornerOff+1], B: pixels[cornerOff+2], A: pixels[cornerOff+3]}
			if gotCorner != bg {
				t.Errorf("rounded corner = %v, want %v", gotCorner, bg)
			}

			// Inside center -> matches ApplyNRGBA within ±2.
			inOff := (32*width + 32) * 4
			gotIn := stdcolor.NRGBA{R: pixels[inOff], G: pixels[inOff+1], B: pixels[inOff+2], A: pixels[inOff+3]}
			want := tc.mat.ApplyNRGBA(bg)
			if absDiffU8(gotIn.R, want.R) > 2 || absDiffU8(gotIn.G, want.G) > 2 || absDiffU8(gotIn.B, want.B) > 2 || absDiffU8(gotIn.A, want.A) > 2 {
				t.Errorf("inside = %v, want %v", gotIn, want)
			}
		})
	}
}

func TestOffscreenBackdropFilterBlur(t *testing.T) {
	const width, height = 64, 64
	d, err := NewOffscreenDriver(width, height, 1)
	if errors.Is(err, ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: width, Height: height}, 1)
	s.SetClearColor(gpu.RGBA8(240, 20, 20, 255))
	s.DrawQuad(gpu.Quad{
		Bounds:     bounds(32, 0, 32, height),
		Background: gpu.RGBA8(20, 20, 240, 255),
	})
	s.DrawBackdropFilter(gpu.BackdropFilterCmd{
		Bounds:     bounds(16, 16, 32, 32),
		BlurRadius: 4,
	})
	if err := d.Render(s); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, width*height*4)
	if err := d.ReadRGBA(pixels); err != nil {
		t.Fatal(err)
	}

	// Unblurred top edge at seam (x=31, y=4) stays pure red.
	topLeft := (4*width + 31) * 4
	if pixels[topLeft] < 230 || pixels[topLeft+2] > 30 {
		t.Errorf("unblurred left seam = %v, want ~[240 20 20 255]", pixels[topLeft:topLeft+4])
	}
	// Blurred center near seam (x=31, y=32) has significant blue mixed in and reduced red.
	blurMid := (32*width + 31) * 4
	if pixels[blurMid] >= 200 || pixels[blurMid+2] <= 60 {
		t.Errorf("blurred seam = %v, expected red/blue mix", pixels[blurMid:blurMid+4])
	}
}

func TestOffscreenMixBlendModes(t *testing.T) {
	const width, height = 64, 64
	d, err := NewOffscreenDriver(width, height, 1)
	if errors.Is(err, ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	bg := stdcolor.NRGBA{R: 180, G: 90, B: 60, A: 255}
	fg := stdcolor.NRGBA{R: 70, G: 200, B: 140, A: 200}
	modes := []blend.Mode{
		blend.Normal,
		blend.Multiply,
		blend.Screen,
		blend.Overlay,
		blend.Darken,
		blend.Lighten,
		blend.ColorDodge,
		blend.ColorBurn,
		blend.HardLight,
		blend.SoftLight,
		blend.Difference,
		blend.Exclusion,
	}

	pixels := make([]byte, width*height*4)
	for _, mode := range modes {
		t.Run(mode.String(), func(t *testing.T) {
			s := gpu.NewScene()
			s.SetViewport(geom.Size{Width: width, Height: height}, 1)
			s.SetClearColor(gpu.RGBA8(bg.R, bg.G, bg.B, bg.A))
			s.PushBlend(mode)
			s.DrawQuad(gpu.Quad{
				Bounds:     bounds(16, 16, 32, 32),
				Background: gpu.RGBA8(fg.R, fg.G, fg.B, fg.A),
			})
			s.PopBlend()

			if err := d.Render(s); err != nil {
				t.Fatal(err)
			}
			if err := d.ReadRGBA(pixels); err != nil {
				t.Fatal(err)
			}

			outOff := (4*width + 4) * 4
			gotOut := stdcolor.NRGBA{R: pixels[outOff], G: pixels[outOff+1], B: pixels[outOff+2], A: pixels[outOff+3]}
			if gotOut != bg {
				t.Errorf("outside = %v, want %v", gotOut, bg)
			}

			inOff := (32*width + 32) * 4
			gotIn := stdcolor.NRGBA{R: pixels[inOff], G: pixels[inOff+1], B: pixels[inOff+2], A: pixels[inOff+3]}
			want := blend.BlendNRGBA(bg, fg, mode)
			if absDiffU8(gotIn.R, want.R) > 2 || absDiffU8(gotIn.G, want.G) > 2 || absDiffU8(gotIn.B, want.B) > 2 || absDiffU8(gotIn.A, want.A) > 2 {
				t.Errorf("%s: got %v, want %v", mode, gotIn, want)
			}
		})
	}
}

func TestNewLayerDriverWithOptionsTransparent(t *testing.T) {
	if _, err := NewLayerDriverWithOptions(0, true); err == nil {
		t.Fatal("expected error for nil CAMetalLayer")
	}
	defer foundation.LockThreadWithPool()()
	layer := mtl.NewLayer()
	if layer.IsNil() {
		t.Skip("CAMetalLayer unavailable")
	}
	layer.SetOpaque(true)
	d, err := NewLayerDriverWithOptions(layer.Ptr(), true)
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
	if layer.IsOpaque() {
		t.Fatal("expected CAMetalLayer to be non-opaque when transparent is true")
	}
}
