package webgl

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func bounds(x, y, w, h float32) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
}

func mixedScene() *gpu.Scene {
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 100, Height: 80}, 2)
	s.DrawShadow(gpu.Shadow{
		Bounds:       bounds(5, 7, 20, 30),
		Offset:       geom.Point{X: 3, Y: 4},
		BlurRadius:   2,
		SpreadRadius: 1,
	})

	s.PushClip(bounds(2, 4, 24, 20), gpu.UniformRadii(3))
	s.DrawQuad(gpu.Quad{})
	s.PushClip(bounds(12, 14, 24, 20), gpu.UniformRadii(1))
	glyph := gpu.GlyphInstance{Region: gpu.AtlasRegion{Page: 2}}
	s.DrawGlyphs(glyph, glyph)
	s.PopClip()
	s.DrawQuad(gpu.Quad{})
	glyph.Region.Page++
	s.DrawGlyphs(glyph)
	s.PopClip()
	s.DrawImage(gpu.ImageQuad{Region: gpu.AtlasRegion{Format: gpu.FormatRGBA8, Page: 3}})
	return s
}

func TestBatcher(t *testing.T) {
	var b Batcher
	b.Build(mixedScene())

	wantBatches := []DrawBatch{
		{First: 0, Count: 5, Format: gpu.FormatR8, Page: 2, Textured: true},
		{First: 5, Count: 1, Format: gpu.FormatR8, Page: 3, Textured: true},
		{First: 6, Count: 1, Format: gpu.FormatRGBA8, Page: 3, Textured: true},
	}
	if !slices.Equal(b.Batches, wantBatches) {
		t.Fatalf("batches = %+v, want %+v", b.Batches, wantBatches)
	}

	shadow := b.Instances[0]
	if shadow.Box != [4]float32{5, 7, 20, 30} || shadow.Bounds != [4]float32{1, 4, 34, 44} {
		t.Errorf("shadow box %v, expanded bounds %v", shadow.Box, shadow.Bounds)
	}

	viewport := [4]float32{0, 0, 100, 80}
	parent := [4]float32{2, 4, 24, 20}
	child := [4]float32{12, 14, 14, 10}

	wantInstances := []struct {
		kind   float32
		clip   [4]float32
		radius float32
	}{
		{KindShadow, viewport, 0},
		{KindQuad, parent, 3},
		{KindGlyph, child, 1},
		{KindGlyph, child, 1},
		{KindQuad, parent, 3},
		{KindGlyph, parent, 3},
		{KindImage, viewport, 0},
	}

	for idx, want := range wantInstances {
		i := b.Instances[idx]
		wantRadii := radii(gpu.UniformRadii(want.radius))
		if i.Kind != want.kind || i.ClipBounds != want.clip || i.ClipRadii != wantRadii {
			t.Errorf("instance %d: kind %g, clip %v, radii %v; want %+v", idx, i.Kind, i.ClipBounds, i.ClipRadii, want)
		}
	}

	if unsafe.Sizeof(Instance{}) != 176 || unsafe.Offsetof(Instance{}.Kind) != 160 {
		t.Fatal("instance layout no longer matches RGBA32F texels")
	}
}

func TestBatcherAllocations(t *testing.T) {
	s := mixedScene()
	var b Batcher

	allocations := testing.AllocsPerRun(100, func() {
		b.Build(s)
	})
	if allocations != 0 {
		t.Fatalf("warm Build allocated %g times", allocations)
	}
}

func BenchmarkBatcher(b *testing.B) {
	s := mixedScene()
	var batcher Batcher
	batcher.Build(s)
	b.ReportAllocs()
	for b.Loop() {
		batcher.Build(s)
	}
}
