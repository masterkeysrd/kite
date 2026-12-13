//go:build darwin

package metal

import (
	"bytes"
	"errors"
	stdcolor "image/color"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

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

func paintCanvas(s *backend.DisplayList, c backend.Color) {
	size, _ := s.Viewport()
	s.DrawRect(backend.Rect{Bounds: geom.Rect{Size: size}, Background: c})
}

func openTestDriver(tb testing.TB) *Driver {
	tb.Helper()
	drv, err := NewDriver()
	if errors.Is(err, ErrNoMetalDevice) {
		tb.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if err := drv.Close(); err != nil {
			tb.Error(err)
		}
	})
	return drv
}

func openTestOffscreen(tb testing.TB, widthPx, heightPx int, scaleFactor float32) (*Driver, *Surface) {
	tb.Helper()
	drv := openTestDriver(tb)
	surf, err := drv.NewOffscreenSurface(widthPx, heightPx, scaleFactor)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if err := surf.Close(); err != nil {
			tb.Error(err)
		}
	})
	return drv, surf
}

func BenchmarkOffscreenRender(b *testing.B) {
	drv, surf := openTestOffscreen(b, 200, 160, 2)

	uploads := []backend.TextureUpload{
		{Page: 2, Format: backend.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: backend.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: backend.FormatRGBA8, Pixels: []byte{255, 255, 255, 255}},
	}
	for i := range uploads {
		uploads[i].PageWidth, uploads[i].PageHeight = 1, 1
		uploads[i].Width, uploads[i].Height = 1, 1
	}
	if err := drv.UploadAtlas(uploads); err != nil {
		b.Fatal(err)
	}
	scene := mixedScene()
	if err := gputest.DrawAndPresent(surf, scene); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if err := gputest.DrawAndPresent(surf, scene); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSurface_Render(b *testing.B) {
	drv := openTestDriver(b)
	s1, err := drv.NewOffscreenSurface(200, 160, 2)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := s1.Close(); err != nil {
			b.Error(err)
		}
	})
	s2, err := drv.NewOffscreenSurface(200, 160, 2)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := s2.Close(); err != nil {
			b.Error(err)
		}
	})

	uploads := []backend.TextureUpload{
		{Page: 2, Format: backend.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: backend.FormatR8, Pixels: []byte{255}},
		{Page: 3, Format: backend.FormatRGBA8, Pixels: []byte{255, 255, 255, 255}},
	}
	for i := range uploads {
		uploads[i].PageWidth, uploads[i].PageHeight = 1, 1
		uploads[i].Width, uploads[i].Height = 1, 1
	}
	if err := drv.UploadAtlas(uploads); err != nil {
		b.Fatal(err)
	}

	scene := mixedScene()
	if err := gputest.DrawAndPresent(s1, scene); err != nil {
		b.Fatal(err)
	}
	if err := gputest.DrawAndPresent(s2, scene); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if err := gputest.DrawAndPresent(s1, scene); err != nil {
			b.Fatal(err)
		}
		if err := gputest.DrawAndPresent(s2, scene); err != nil {
			b.Fatal(err)
		}
	}
}

func TestOffscreenScene(t *testing.T) {
	const width, height = 128, 128
	drv, surf := openTestOffscreen(t, width, height, 2)

	atlas := gpu.NewAtlas(16)
	glyph, err := atlas.Insert(gpu.GlyphAtlasKey(1, 2, 3), backend.FormatR8, 2, 2, bytes.Repeat([]byte{128}, 4))
	if err != nil {
		t.Fatal(err)
	}
	image, err := atlas.Insert(gpu.ImageAtlasKey(1), backend.FormatRGBA8, 2, 2, bytes.Repeat([]byte{190, 120, 60, 255}, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := drv.UploadAtlas(atlas.DrainUploads()); err != nil {
		t.Fatal(err)
	}
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 64, Height: 64}, 2)
	paintCanvas(s, backend.RGBA8(20, 40, 60, 255))
	box := bounds(6, 6, 20, 18)
	white := backend.RGBA8(255, 255, 255, 255)
	s.DrawShadow(backend.Shadow{Bounds: box, Offset: geom.Point{X: 3, Y: 3}, BlurRadius: 2, SpreadRadius: 1, CornerRadii: backend.UniformRadii(3), Color: backend.RGBA8(0, 0, 0, 255)})
	s.DrawRect(backend.Rect{Bounds: box, Background: backend.RGBA8(30, 210, 90, 255), BorderColor: white, BorderWidths: backend.UniformBorder(2), CornerRadii: backend.UniformRadii(3)})
	s.Clip(bounds(40, 6, 12, 12), backend.UniformRadii(4)).
		DrawRect(backend.Rect{Bounds: bounds(32, 0, 30, 30), Background: white})
	s.DrawGlyphs(backend.Glyph{Bounds: bounds(6, 40, 12, 12), Region: glyph, Color: white})
	s.DrawImage(backend.Image{Bounds: bounds(32, 40, 12, 12), Region: image, Tint: white})
	if err := gputest.DrawAndPresent(surf, s); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, width*height*4)
	if err := surf.ReadRGBA(pixels); err != nil {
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

func TestDriverMultipleOffscreenSurfaces(t *testing.T) {
	drv := openTestDriver(t)

	const w1, h1 = 64, 64
	s1, err := drv.NewOffscreenSurface(w1, h1, 1)
	if err != nil {
		t.Fatal(err)
	}
	const w2, h2 = 96, 96
	s2, err := drv.NewOffscreenSurface(w2, h2, 1)
	if err != nil {
		_ = s1.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s2.Close(); err != nil {
			t.Error(err)
		}
	})

	atlas := gpu.NewAtlas(16)
	glyph, err := atlas.Insert(gpu.GlyphAtlasKey(7, 8, 9), backend.FormatR8, 2, 2, bytes.Repeat([]byte{255}, 4))
	if err != nil {
		t.Fatal(err)
	}
	img, err := atlas.Insert(gpu.ImageAtlasKey(42), backend.FormatRGBA8, 2, 2, bytes.Repeat([]byte{10, 180, 220, 255}, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := drv.UploadAtlas(atlas.DrainUploads()); err != nil {
		t.Fatal(err)
	}

	white := backend.RGBA8(255, 255, 255, 255)
	scene1 := backend.NewDisplayList()
	scene1.SetViewport(geom.Size{Width: w1, Height: h1}, 1)
	paintCanvas(scene1, backend.RGBA8(15, 25, 35, 255))
	scene1.DrawGlyphs(backend.Glyph{Bounds: bounds(8, 8, 16, 16), Region: glyph, Color: backend.RGBA8(240, 80, 40, 255)})
	scene1.DrawImage(backend.Image{Bounds: bounds(32, 8, 16, 16), Region: img, Tint: white})
	if err := gputest.DrawAndPresent(s1, scene1); err != nil {
		t.Fatal(err)
	}

	px1 := make([]byte, w1*h1*4)
	if err := s1.ReadRGBA(px1); err != nil {
		t.Fatal(err)
	}
	if got := [4]byte(px1[(2*w1+2)*4:][:4]); got != ([4]byte{15, 25, 35, 255}) {
		t.Fatalf("surface 1 clear = %v, want [15 25 35 255]", got)
	}
	if got := [4]byte(px1[(16*w1+16)*4:][:4]); got != ([4]byte{240, 80, 40, 255}) {
		t.Fatalf("surface 1 glyph = %v, want [240 80 40 255]", got)
	}
	if got := [4]byte(px1[(16*w1+40)*4:][:4]); got != ([4]byte{10, 180, 220, 255}) {
		t.Fatalf("surface 1 image = %v, want [10 180 220 255]", got)
	}

	if err := s1.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gputest.DrawAndPresent(s1, scene1); !errors.Is(err, errClosed) {
		t.Fatalf("closed surface Render = %v, want %v", err, errClosed)
	}

	scene2 := backend.NewDisplayList()
	scene2.SetViewport(geom.Size{Width: w2, Height: h2}, 1)
	paintCanvas(scene2, backend.RGBA8(45, 55, 65, 255))
	scene2.DrawGlyphs(backend.Glyph{Bounds: bounds(12, 48, 20, 20), Region: glyph, Color: backend.RGBA8(90, 230, 120, 255)})
	scene2.DrawImage(backend.Image{Bounds: bounds(48, 48, 20, 20), Region: img, Tint: white})
	if err := gputest.DrawAndPresent(s2, scene2); err != nil {
		t.Fatal(err)
	}

	px2 := make([]byte, w2*h2*4)
	if err := s2.ReadRGBA(px2); err != nil {
		t.Fatal(err)
	}
	if got := [4]byte(px2[(4*w2+4)*4:][:4]); got != ([4]byte{45, 55, 65, 255}) {
		t.Fatalf("surface 2 clear = %v, want [45 55 65 255]", got)
	}
	if got := [4]byte(px2[(58*w2+22)*4:][:4]); got != ([4]byte{90, 230, 120, 255}) {
		t.Fatalf("surface 2 glyph = %v, want [90 230 120 255]", got)
	}
	if got := [4]byte(px2[(58*w2+58)*4:][:4]); got != ([4]byte{10, 180, 220, 255}) {
		t.Fatalf("surface 2 image = %v, want [10 180 220 255]", got)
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
	_, surf := openTestOffscreen(t, width, height, 1)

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
			s := backend.NewDisplayList()
			s.SetViewport(geom.Size{Width: width, Height: height}, 1)
			paintCanvas(s, backend.RGBA8(bg.R, bg.G, bg.B, bg.A))
			s.DrawBackdropFilter(backend.BackdropFilter{
				Bounds:      bounds(16, 16, 32, 32),
				CornerRadii: backend.UniformRadii(6),
				Matrix:      tc.mat,
				HasMatrix:   true,
			})
			if err := gputest.DrawAndPresent(surf, s); err != nil {
				t.Fatal(err)
			}
			if err := surf.ReadRGBA(pixels); err != nil {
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
	_, surf := openTestOffscreen(t, width, height, 1)

	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: width, Height: height}, 1)
	paintCanvas(s, backend.RGBA8(240, 20, 20, 255))
	s.DrawRect(backend.Rect{
		Bounds:     bounds(32, 0, 32, height),
		Background: backend.RGBA8(20, 20, 240, 255),
	})
	s.DrawBackdropFilter(backend.BackdropFilter{
		Bounds:     bounds(16, 16, 32, 32),
		BlurRadius: 4,
	})
	if err := gputest.DrawAndPresent(surf, s); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, width*height*4)
	if err := surf.ReadRGBA(pixels); err != nil {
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
	_, surf := openTestOffscreen(t, width, height, 1)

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
			s := backend.NewDisplayList()
			s.SetViewport(geom.Size{Width: width, Height: height}, 1)
			paintCanvas(s, backend.RGBA8(bg.R, bg.G, bg.B, bg.A))
			s.Layer(backend.LayerOptions{Blend: backend.BlendMode(mode)}).DrawRect(backend.Rect{
				Bounds:     bounds(16, 16, 32, 32),
				Background: backend.RGBA8(fg.R, fg.G, fg.B, fg.A),
			})

			if err := gputest.DrawAndPresent(surf, s); err != nil {
				t.Fatal(err)
			}
			if err := surf.ReadRGBA(pixels); err != nil {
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

func TestNewLayerSurfaceTransparent(t *testing.T) {
	drv := openTestDriver(t)
	if _, err := drv.NewLayerSurface(0, true); err == nil {
		t.Fatal("expected error for nil CAMetalLayer")
	}
	defer foundation.LockThreadWithPool()()
	layer := mtl.NewLayer()
	if layer.IsNil() {
		t.Skip("CAMetalLayer unavailable")
	}
	layer.SetOpaque(true)
	surf, err := drv.NewLayerSurface(layer.Ptr(), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := surf.Close(); err != nil {
			t.Error(err)
		}
	})
	if layer.IsOpaque() {
		t.Fatal("expected CAMetalLayer to be non-opaque when transparent is true")
	}
}

func TestSurfaceSetTransparentTogglesLayerOpaque(t *testing.T) {
	drv := openTestDriver(t)
	defer foundation.LockThreadWithPool()()
	layer := mtl.NewLayer()
	if layer.IsNil() {
		t.Skip("CAMetalLayer unavailable")
	}
	layer.SetOpaque(true)
	surf, err := drv.NewLayerSurface(layer.Ptr(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := surf.Close(); err != nil {
			t.Error(err)
		}
	})

	if !surf.SupportsTransparent() {
		t.Fatal("expected SupportsTransparent() == true for a layer-backed surface")
	}
	if !layer.IsOpaque() {
		t.Fatal("expected CAMetalLayer to start opaque")
	}

	surf.SetTransparent(true)
	if layer.IsOpaque() {
		t.Fatal("expected layer to be non-opaque after SetTransparent(true)")
	}

	surf.SetTransparent(false)
	if !layer.IsOpaque() {
		t.Fatal("expected layer to be opaque again after SetTransparent(false)")
	}

	offscreen, err := drv.NewOffscreenSurface(64, 64, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := offscreen.Close(); err != nil {
			t.Error(err)
		}
	})
	if offscreen.SupportsTransparent() {
		t.Fatal("expected SupportsTransparent() == false for an offscreen surface")
	}
	offscreen.SetTransparent(true)
}
