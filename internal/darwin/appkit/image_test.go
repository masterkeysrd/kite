package appkit

import (
	"image"
	"image/color"
	"testing"
)

func TestImageToRGBA(t *testing.T) {
	t.Run("nil image", func(t *testing.T) {
		rgba, w, h := ImageToRGBA(nil)
		if rgba != nil || w != 0 || h != 0 {
			t.Fatalf("ImageToRGBA(nil) = (%v, %d, %d), want (nil, 0, 0)", rgba, w, h)
		}
	})

	t.Run("empty bounds", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 0, 0))
		rgba, w, h := ImageToRGBA(img)
		if rgba != nil || w != 0 || h != 0 {
			t.Fatalf("ImageToRGBA(empty) = (%v, %d, %d), want (nil, 0, 0)", rgba, w, h)
		}
	})

	t.Run("RGBA subimage fast path", func(t *testing.T) {
		parent := image.NewRGBA(image.Rect(0, 0, 4, 4))
		parent.SetRGBA(1, 1, color.RGBA{R: 10, G: 20, B: 30, A: 40})
		parent.SetRGBA(2, 1, color.RGBA{R: 50, G: 60, B: 70, A: 80})
		parent.SetRGBA(1, 2, color.RGBA{R: 90, G: 100, B: 110, A: 120})
		parent.SetRGBA(2, 2, color.RGBA{R: 130, G: 140, B: 150, A: 160})

		sub := parent.SubImage(image.Rect(1, 1, 3, 3))
		rgba, w, h := ImageToRGBA(sub)
		if w != 2 || h != 2 {
			t.Fatalf("dims = (%d, %d), want (2, 2)", w, h)
		}
		want := []byte{
			10, 20, 30, 40, 50, 60, 70, 80,
			90, 100, 110, 120, 130, 140, 150, 160,
		}
		if len(rgba) != len(want) {
			t.Fatalf("len = %d, want %d", len(rgba), len(want))
		}
		for i := range want {
			if rgba[i] != want[i] {
				t.Fatalf("rgba[%d] = %d, want %d (full=%v)", i, rgba[i], want[i], rgba)
			}
		}
	})

	t.Run("NRGBA premultiplication", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(10, 20, 12, 21))
		img.SetNRGBA(10, 20, color.NRGBA{R: 255, G: 0, B: 128, A: 128})
		img.SetNRGBA(11, 20, color.NRGBA{R: 255, G: 255, B: 255, A: 0})

		rgba, w, h := ImageToRGBA(img)
		if w != 2 || h != 1 {
			t.Fatalf("dims = (%d, %d), want (2, 1)", w, h)
		}
		// Pixel 0: premultiplied by 128/255: R=128, G=0, B=64, A=128
		if rgba[0] != 128 || rgba[1] != 0 || rgba[2] != 64 || rgba[3] != 128 {
			t.Fatalf("pixel 0 = %v, want [128 0 64 128]", rgba[:4])
		}
		// Pixel 1: fully transparent -> [0 0 0 0]
		if rgba[4] != 0 || rgba[5] != 0 || rgba[6] != 0 || rgba[7] != 0 {
			t.Fatalf("pixel 1 = %v, want [0 0 0 0]", rgba[4:8])
		}
	})
}

func BenchmarkImageToRGBA(b *testing.B) {
	rgbaSrc := image.NewRGBA(image.Rect(0, 0, 32, 32))
	nrgbaSrc := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			rgbaSrc.SetRGBA(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 128, A: 255})
			nrgbaSrc.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 8), G: uint8(y * 8), B: 128, A: 200})
		}
	}

	b.Run("RGBA_32x32", func(b *testing.B) {
		b.ReportAllocs()
		var sink []byte
		for b.Loop() {
			sink, _, _ = ImageToRGBA(rgbaSrc)
		}
		_ = sink
	})
	b.Run("NRGBA_32x32", func(b *testing.B) {
		b.ReportAllocs()
		var sink []byte
		for b.Loop() {
			sink, _, _ = ImageToRGBA(nrgbaSrc)
		}
		_ = sink
	})
}
