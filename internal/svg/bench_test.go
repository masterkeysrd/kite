package svg

import (
	"strconv"
	"testing"
)

const (
	benchTextures   = 430
	benchPlacements = 900
	benchShapes     = 60
	benchPNGBytes   = 600
)

// BenchmarkGFXSizedDocument writes a document shaped like a GFX scene dump:
// a few hundred embedded glyph textures, about nine hundred placements and a
// few dozen rounded shapes.
func BenchmarkGFXSizedDocument(b *testing.B) {
	png := make([]byte, benchPNGBytes)
	for i := range png {
		png[i] = byte(i * 7)
	}
	ids := make([]string, benchTextures)
	for i := range ids {
		ids[i] = "texture" + strconv.Itoa(i)
	}
	fill := Attrs{Fill: RGB(30, 41, 59), FillOpacity: 0.8, EvenOdd: true}

	b.ReportAllocs()
	var path PathData
	var size int
	for range b.N {
		w := NewWriter(Options{Width: 960, Height: 680, Standalone: true})
		for i := range benchShapes {
			path.Reset()
			path.RoundRect(float64(i), float64(i), 200, 40, Radii{TopLeft: 8, TopRight: 8})
			w.Path(path, fill)
		}
		for _, id := range ids {
			w.Defs()
			w.Image(0, 0, 1, 1, png, Attrs{ID: id})
			w.End()
		}
		for i := range benchPlacements {
			w.Use(ids[i%benchTextures], Attrs{
				Opacity: 1,
				Transform: Transform{
					X: float64(i) * 7.5, Y: 17.5, ScaleX: 9.5, ScaleY: 10, Scaled: true,
				},
			})
		}
		size = len(w.Bytes())
	}
	b.SetBytes(int64(size))
}
