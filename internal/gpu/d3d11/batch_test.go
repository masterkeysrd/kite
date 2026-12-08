package d3d11

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func bounds(x, y, w, h float32) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
}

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
	want := []DrawBatch{
		{0, 5, gpu.FormatR8, 2, true},
		{5, 1, gpu.FormatR8, 3, true},
		{6, 1, gpu.FormatRGBA8, 3, true},
	}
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

func TestBatcherColorGlyph(t *testing.T) {
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 64, Height: 64}, 1)
	s.DrawGlyphs(gpu.GlyphInstance{
		Bounds:  bounds(4, 5, 12, 12),
		Region:  gpu.AtlasRegion{Format: gpu.FormatRGBA8, Page: 1},
		Color:   gpu.Color{R: 0.2, G: 0.4, B: 0.6, A: 0.5},
		IsColor: true,
	})
	var b Batcher
	b.Build(s)
	if len(b.Instances) != 1 {
		t.Fatalf("instances = %d, want 1", len(b.Instances))
	}
	got := b.Instances[0]
	if got.KindAndPadding[0] != KindImage {
		t.Errorf("color glyph kind = %d, want %d", got.KindAndPadding[0], KindImage)
	}
	if got.Color != [4]float32{1, 1, 1, 0.5} {
		t.Errorf("color glyph tint = %v, want [1 1 1 0.5]", got.Color)
	}
}

func TestInstanceLayout(t *testing.T) {
	const wantSize = 176
	if got := unsafe.Sizeof(Instance{}); got != wantSize {
		t.Fatalf("Instance is %d bytes, HLSL expects %d", got, wantSize)
	}
	if got := unsafe.Offsetof(Instance{}.KindAndPadding); got != 160 {
		t.Fatalf("KindAndPadding sits at offset %d, HLSL expects 160", got)
	}

	instance := reflect.TypeFor[Instance]()
	for i := range instance.NumField() {
		field := instance.Field(i)
		if field.Type.Size() != 16 {
			t.Errorf("field %s is %d bytes, want 16", field.Name, field.Type.Size())
		}
		if want := uintptr(i) * 16; field.Offset != want {
			t.Errorf("field %s at offset %d, want %d", field.Name, field.Offset, want)
		}
	}
}

func TestUniformLayouts(t *testing.T) {
	if got := unsafe.Sizeof(viewportUniform{}); got != 16 {
		t.Fatalf("viewportUniform is %d bytes, HLSL expects 16", got)
	}
	if got := unsafe.Offsetof(viewportUniform{}.Scale); got != 8 {
		t.Fatalf("viewportUniform.Scale at offset %d, want 8", got)
	}
	if got := unsafe.Sizeof(batchUniform{}); got != 16 {
		t.Fatalf("batchUniform is %d bytes, HLSL expects 16", got)
	}
	if got := unsafe.Offsetof(batchUniform{}.FirstInstance); got != 0 {
		t.Fatalf("batchUniform.FirstInstance at offset %d, want 0", got)
	}
}

func TestBatcherAllocations(t *testing.T) {
	s := mixedScene()
	var b Batcher
	if n := testing.AllocsPerRun(100, func() { b.Build(s) }); n != 0 {
		t.Fatalf("warm Build allocated %g times", n)
	}
}

func TestShaderSource(t *testing.T) {
	if shaderSource == "" {
		t.Fatal("embedded shaders.hlsl is empty")
	}
	for _, token := range []string{
		"VSMain",
		"PSMain",
		"KindQuad",
		"KindShadow",
		"KindGlyph",
		"KindImage",
		"KindCopy",
		"KindBlurH",
		"KindBackdropFilter",
		"KindBlendComposite",
		"StructuredBuffer<Instance>",
		"cbuffer Viewport",
		"cbuffer Batch",
	} {
		if !strings.Contains(shaderSource, token) {
			t.Errorf("shaders.hlsl missing expected token %q", token)
		}
	}
}

func BenchmarkBatcherBuild(b *testing.B) {
	s := mixedScene()
	var batcher Batcher
	batcher.Build(s)
	b.ReportAllocs()
	for b.Loop() {
		batcher.Build(s)
	}
}

func TestBatcherEffects(t *testing.T) {
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 100, Height: 80}, 1)
	s.DrawQuad(gpu.Quad{Bounds: bounds(0, 0, 100, 80)})
	s.DrawBackdropFilter(gpu.BackdropFilterCmd{
		Bounds:     bounds(10, 10, 40, 30),
		BlurRadius: 4,
		Matrix:     blend.Invert(1),
		HasMatrix:  true,
	})
	s.PushBlend(blend.Multiply)
	s.DrawQuad(gpu.Quad{Bounds: bounds(15, 15, 20, 20)})
	s.PopBlend()

	var b Batcher
	batches := b.Build(s)
	if len(batches) != 2 {
		t.Fatalf("batches = %d, want 2", len(batches))
	}
	wantSteps := []StepKind{StepDraw, StepBackdropFilter, StepPushBlend, StepDraw, StepPopBlend}
	if len(b.Steps) != len(wantSteps) {
		t.Fatalf("steps = %+v, want %d", b.Steps, len(wantSteps))
	}
	for i, k := range wantSteps {
		if b.Steps[i].Kind != k {
			t.Errorf("step[%d] = %v, want %v", i, b.Steps[i].Kind, k)
		}
	}
	if !b.Steps[1].HasBlur || b.CopyIndex < 0 {
		t.Fatalf("expected blur step and valid CopyIndex, got %+v copy=%d", b.Steps[1], b.CopyIndex)
	}
}

func TestBatcherScopedEffectBounds(t *testing.T) {
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 1000, Height: 800}, 1)
	s.DrawQuad(gpu.Quad{Bounds: bounds(0, 0, 1000, 800)})

	s.DrawBackdropFilter(gpu.BackdropFilterCmd{
		Bounds:    bounds(200, 150, 100, 60),
		Matrix:    blend.Grayscale(1),
		HasMatrix: true,
	})
	s.DrawBackdropFilter(gpu.BackdropFilterCmd{
		Bounds:     bounds(400, 300, 100, 50),
		BlurRadius: 4,
	})

	s.PushBlend(blend.Screen)
	s.DrawQuad(gpu.Quad{Bounds: bounds(100, 100, 40, 20)})
	s.PushBlend(blend.Multiply)
	s.DrawQuad(gpu.Quad{Bounds: bounds(150, 110, 30, 50)})
	s.PopBlend()
	s.PopBlend()

	s.PushBlend(blend.Overlay)
	s.PopBlend()

	var b Batcher
	b.Build(s)

	var matrixStep, blurStep, innerPop, outerPop *RenderStep
	popCount := 0
	for i := range b.Steps {
		st := &b.Steps[i]
		switch st.Kind {
		case StepBackdropFilter:
			if st.HasBlur {
				blurStep = st
			} else {
				matrixStep = st
			}
		case StepPopBlend:
			popCount++
			if popCount == 1 {
				innerPop = st
			} else {
				outerPop = st
			}
		}
	}
	if popCount != 2 {
		t.Fatalf("popCount = %d, want 2 (empty blend should be elided)", popCount)
	}
	if matrixStep == nil || blurStep == nil || innerPop == nil || outerPop == nil {
		t.Fatalf("missing expected effect steps: %+v", b.Steps)
	}

	if got, want := b.Instances[matrixStep.CopyIndex].Bounds, ([4]float32{199, 149, 102, 62}); got != want {
		t.Errorf("matrix backdrop copy bounds = %v, want %v", got, want)
	}
	if got, want := b.Instances[blurStep.CopyIndex].Bounds, ([4]float32{387, 287, 126, 76}); got != want {
		t.Errorf("blur backdrop copy bounds = %v, want %v", got, want)
	}
	if got, want := b.Instances[blurStep.InstanceIndex].Bounds, ([4]float32{399, 287, 102, 76}); got != want {
		t.Errorf("blurH bounds = %v, want %v", got, want)
	}
	if got, want := b.Instances[innerPop.CopyIndex].Bounds, ([4]float32{149, 109, 32, 52}); got != want {
		t.Errorf("inner blend copy bounds = %v, want %v", got, want)
	}
	if got, want := b.Instances[innerPop.InstanceIndex].Bounds, ([4]float32{149, 109, 32, 52}); got != want {
		t.Errorf("inner blend composite bounds = %v, want %v", got, want)
	}
	if got, want := b.Instances[outerPop.CopyIndex].Bounds, ([4]float32{99, 99, 83, 63}); got != want {
		t.Errorf("outer blend copy bounds = %v, want %v", got, want)
	}
	if got, want := b.Instances[outerPop.InstanceIndex].Bounds, ([4]float32{99, 99, 83, 63}); got != want {
		t.Errorf("outer blend composite bounds = %v, want %v", got, want)
	}
}
