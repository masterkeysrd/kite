package vulkan

import (
	"reflect"
	"slices"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func bounds(x, y, w, h float32) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
}

// mixedScene is the same scene internal/gpu/metal uses, so both backends can be held to the
// same batching and pixel results.
func mixedScene() *gpu.Scene {
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 100, Height: 80}, 2)
	s.DrawShadow(gpu.Shadow{Bounds: bounds(5, 7, 20, 30), Offset: geom.Point{X: 3, Y: 4}, BlurRadius: 2, SpreadRadius: 1})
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
	want := []DrawBatch{{0, 5, gpu.FormatR8, 2, true}, {5, 1, gpu.FormatR8, 3, true}, {6, 1, gpu.FormatRGBA8, 3, true}}
	if !slices.Equal(b.Batches, want) {
		t.Fatalf("batches = %+v, want %+v", b.Batches, want)
	}

	shadow := b.Instances[0]
	if shadow.Box != [4]float32{5, 7, 20, 30} || shadow.Bounds != [4]float32{1, 4, 34, 44} {
		t.Errorf("shadow box %v, expanded bounds %v", shadow.Box, shadow.Bounds)
	}

	viewport := [4]float32{0, 0, 100, 80}
	parent := [4]float32{2, 4, 24, 20}
	child := [4]float32{12, 14, 14, 10}
	for idx, want := range []struct {
		kind   uint32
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
	} {
		i := b.Instances[idx]
		if i.KindAndPadding[0] != want.kind || i.ClipBounds != want.clip || i.ClipRadii != radii(gpu.UniformRadii(want.radius)) {
			t.Errorf("instance %d: kind %d, clip %v, radii %v; want %+v", idx, i.KindAndPadding[0], i.ClipBounds, i.ClipRadii, want)
		}
	}
}

// TestInstanceLayout guards the contract with the shaders. std430 gives each vec4/uvec4 a
// 16-byte stride with no padding, so member n of the shader struct sits at byte n*16; any
// change to Instance must be mirrored in sdf.vert and sdf.frag.
func TestInstanceLayout(t *testing.T) {
	const sizeofSPIRVInstance = 176
	if got := unsafe.Sizeof(Instance{}); got != sizeofSPIRVInstance {
		t.Fatalf("Instance is %d bytes, shaders expect %d", got, sizeofSPIRVInstance)
	}
	if got := unsafe.Offsetof(Instance{}.KindAndPadding); got != 160 {
		t.Fatalf("KindAndPadding sits at offset %d, shaders expect 160", got)
	}

	instance := reflect.TypeFor[Instance]()
	for i := range instance.NumField() {
		field := instance.Field(i)
		if field.Type.Size() != 16 {
			t.Errorf("field %s is %d bytes; the shader struct needs every member to be one vec4",
				field.Name, field.Type.Size())
		}
		if want := uintptr(i) * 16; field.Offset != want {
			t.Errorf("field %s at offset %d, shaders expect %d", field.Name, field.Offset, want)
		}
	}
}

// TestViewportUniformLayout pins the uniform block layout shared with the shaders: vec2 size,
// float scale, float padding.
func TestViewportUniformLayout(t *testing.T) {
	if unsafe.Sizeof(viewportUniform{}) != 16 {
		t.Fatalf("viewport uniform is %d bytes, shaders expect 16", unsafe.Sizeof(viewportUniform{}))
	}
	if unsafe.Offsetof(viewportUniform{}.Scale) != 8 {
		t.Fatalf("scale at offset %d, shaders expect 8", unsafe.Offsetof(viewportUniform{}.Scale))
	}
}

func TestBatcherAllocations(t *testing.T) {
	s := mixedScene()
	var b Batcher
	if n := testing.AllocsPerRun(100, func() { b.Build(s) }); n != 0 {
		t.Fatalf("warm Build allocated %g times", n)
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
