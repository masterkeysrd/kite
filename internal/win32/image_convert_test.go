package win32

import (
	"image"
	"image/color"
	"testing"
)

func TestImageToPremultipliedBGRA(t *testing.T) {
	t.Run("invalid inputs return nil", func(t *testing.T) {
		valid := image.NewNRGBA(image.Rect(0, 0, 4, 4))
		empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
		if got := ImageToPremultipliedBGRA(nil, 16, 16); got != nil {
			t.Errorf("nil image = %v, want nil", got)
		}
		if got := ImageToPremultipliedBGRA(empty, 16, 16); got != nil {
			t.Errorf("empty image = %v, want nil", got)
		}
		if got := ImageToPremultipliedBGRA(valid, 0, 16); got != nil {
			t.Errorf("zero width = %v, want nil", got)
		}
		if got := ImageToPremultipliedBGRA(valid, 16, -1); got != nil {
			t.Errorf("negative height = %v, want nil", got)
		}
	})

	t.Run("exact 1:1 premultiplication and BGRA top-down order", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(10, 20, 12, 22))
		// Top-left (10,20): opaque RGB(10, 20, 30) -> BGRA(30, 20, 10, 255)
		img.SetNRGBA(10, 20, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
		// Top-right (11,20): semi-transparent red (255, 0, 0, 128) -> BGRA(0, 0, 128, 128)
		img.SetNRGBA(11, 20, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
		// Bottom-left (10,21): transparent with non-zero RGB -> BGRA(0, 0, 0, 0)
		img.SetNRGBA(10, 21, color.NRGBA{R: 200, G: 150, B: 100, A: 0})
		// Bottom-right (11,21): opaque blue -> BGRA(255, 0, 0, 255)
		img.SetNRGBA(11, 21, color.NRGBA{R: 0, G: 0, B: 255, A: 255})

		got := ImageToPremultipliedBGRA(img, 2, 2)
		want := []byte{
			30, 20, 10, 255, 0, 0, 128, 128,
			0, 0, 0, 0, 255, 0, 0, 255,
		}
		if len(got) != len(want) {
			t.Fatalf("len(got) = %d, want %d", len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("byte[%d] = %d, want %d (got=%v)", i, got[i], want[i], got)
			}
		}
	})

	t.Run("downscale 4x4 to 2x2 area averages", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
		// Top-left 2x2 quadrant: half white opaque, half transparent -> 50% white premul
		for y := range 2 {
			for x := range 2 {
				if x == 0 {
					img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
				} else {
					img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
				}
			}
		}
		// Top-right 2x2 quadrant: solid green
		for y := range 2 {
			for x := 2; x < 4; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 200, B: 0, A: 255})
			}
		}
		// Bottom 4x2: solid blue
		for y := 2; y < 4; y++ {
			for x := range 4 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
			}
		}

		got := ImageToPremultipliedBGRA(img, 2, 2)
		if len(got) != 16 {
			t.Fatalf("len(got) = %d, want 16", len(got))
		}
		// (0,0) should be ~(128,128,128,128)
		if got[0] < 126 || got[0] > 129 || got[3] < 126 || got[3] > 129 {
			t.Errorf("top-left downscaled = %v, want ~[128 128 128 128]", got[0:4])
		}
		// (1,0) should be [0, 200, 0, 255]
		if got[4] != 0 || got[5] != 200 || got[6] != 0 || got[7] != 255 {
			t.Errorf("top-right downscaled = %v, want [0 200 0 255]", got[4:8])
		}
		// (0,1) and (1,1) should be [255, 0, 0, 255]
		if got[8] != 255 || got[9] != 0 || got[10] != 0 || got[11] != 255 {
			t.Errorf("bottom-left downscaled = %v, want [255 0 0 255]", got[8:12])
		}
	})

	t.Run("upscale and mixed aspect preserve premultiplied invariant", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(0, 0, 2, 4))
		img.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 128, B: 64, A: 180})
		img.SetNRGBA(1, 3, color.NRGBA{R: 40, G: 200, B: 255, A: 255})

		for _, sz := range [][2]int{{16, 16}, {8, 2}, {3, 7}} {
			got := ImageToPremultipliedBGRA(img, sz[0], sz[1])
			if len(got) != sz[0]*sz[1]*4 {
				t.Fatalf("size %v len = %d, want %d", sz, len(got), sz[0]*sz[1]*4)
			}
			for i := 0; i < len(got); i += 4 {
				b, g, r, a := got[i], got[i+1], got[i+2], got[i+3]
				if b > a || g > a || r > a {
					t.Fatalf("size %v pixel %d violated premultiplied invariant: BGRA=(%d,%d,%d,%d)",
						sz, i/4, b, g, r, a)
				}
			}
		}
	})
}

func BenchmarkImageToPremultipliedBGRA(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 8), G: uint8(y * 8), B: 128, A: 200})
		}
	}

	b.Run("32x32", func(b *testing.B) {
		b.ReportAllocs()
		var sink []byte
		for b.Loop() {
			sink = ImageToPremultipliedBGRA(src, 32, 32)
		}
		_ = sink
	})
	b.Run("32x32_to_24x24", func(b *testing.B) {
		b.ReportAllocs()
		var sink []byte
		for b.Loop() {
			sink = ImageToPremultipliedBGRA(src, 24, 24)
		}
		_ = sink
	})
}
