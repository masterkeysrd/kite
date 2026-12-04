package gpu

import "testing"

func drawFrame(scene *Scene) {
	foreground := RGBA8(255, 255, 255, 255)
	for row := range 100 {
		bounds := rect(0, float32(row*24), 320, 24)
		scene.PushClip(bounds, UniformRadii(2))
		scene.DrawShadow(Shadow{Bounds: bounds, BlurRadius: 2, Color: RGBA8(0, 0, 0, 64)})
		scene.DrawQuad(Quad{Bounds: bounds, Background: RGBA8(16, 32, 64, 255)})
		scene.DrawImage(ImageQuad{Bounds: rect(2, bounds.Origin.Y, 16, 16), Opacity: 1, Tint: foreground})
		var label [7]GlyphInstance
		for i := range label {
			label[i] = GlyphInstance{Bounds: rect(float32(24+i*8), bounds.Origin.Y, 8, 16), Region: AtlasRegion{X: uint16(i * 8), Width: 8, Height: 16}, Color: foreground}
		}
		scene.DrawGlyphs(label[:]...)
		scene.PopClip()
	}
}

func BenchmarkScene1000Primitives(b *testing.B) {
	scene := NewScene()
	drawFrame(scene)
	b.ReportAllocs()
	for b.Loop() {
		scene.Reset()
		drawFrame(scene)
	}
}
