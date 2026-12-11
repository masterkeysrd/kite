package batch

import (
	"math"
	"reflect"
	"slices"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

var (
	bounds     = gputest.Rect
	mixedScene = gputest.MixedScene
)

func TestBatcher(t *testing.T) {
	var b Batcher
	b.Build(mixedScene())

	wantBatches := []DrawBatch{
		{First: 0, Count: 5, Format: backend.FormatR8, Page: 2, Textured: true},
		{First: 5, Count: 1, Format: backend.FormatR8, Page: 3, Textured: true},
		{First: 6, Count: 1, Format: backend.FormatRGBA8, Page: 3, Textured: true},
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
	}
	for idx, want := range wantInstances {
		i := b.Instances[idx]
		if i.KindAndPadding[0] != want.kind || i.ClipBounds != want.clip || i.ClipRadii != radii(backend.UniformRadii(want.radius)) {
			t.Errorf("instance %d: kind %d, clip %v, radii %v; want %+v", idx, i.KindAndPadding[0], i.ClipBounds, i.ClipRadii, want)
		}
	}
}

func TestFloatTailEncoding(t *testing.T) {
	b := Batcher{FloatTail: true}
	b.Build(mixedScene())

	glyph := b.Instances[2]
	gotKind := math.Float32frombits(glyph.KindAndPadding[0])
	gotW := math.Float32frombits(glyph.KindAndPadding[1])
	gotH := math.Float32frombits(glyph.KindAndPadding[2])
	if gotKind != float32(KindGlyph) || gotW != 8 || gotH != 14 {
		t.Errorf("float glyph tail = (kind=%g, w=%g, h=%g), want (%d, 8, 14)", gotKind, gotW, gotH, KindGlyph)
	}

	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 100, Height: 80}, 1)
	s.DrawBackdropFilter(backend.BackdropFilter{
		Bounds:     bounds(10, 10, 40, 30),
		BlurRadius: 4,
		Matrix:     blend.Invert(1),
		HasMatrix:  true,
	})
	s.PushBlend(backend.BlendMultiply)
	s.DrawRect(backend.Rect{Bounds: bounds(15, 15, 20, 20)})
	s.PopBlend()

	b.Build(s)
	blurInst := b.Instances[b.Steps[0].InstanceIndex]
	if k := math.Float32frombits(blurInst.KindAndPadding[0]); k != float32(KindBlurH) {
		t.Errorf("blurH kind = %g, want %d", k, KindBlurH)
	}
	if r := math.Float32frombits(blurInst.KindAndPadding[2]); r != 4 {
		t.Errorf("blurH radius = %g, want 4", r)
	}
	bfInst := b.Instances[b.Steps[0].InstanceIndex+1]
	if k := math.Float32frombits(bfInst.KindAndPadding[0]); k != float32(KindBackdropFilter) {
		t.Errorf("backdrop kind = %g, want %d", k, KindBackdropFilter)
	}
	if hm := math.Float32frombits(bfInst.KindAndPadding[3]); hm != 1 {
		t.Errorf("backdrop hasMatrix = %g, want 1", hm)
	}
	compInst := b.Instances[b.Steps[3].InstanceIndex]
	if k := math.Float32frombits(compInst.KindAndPadding[0]); k != float32(KindBlendComposite) {
		t.Errorf("blend kind = %g, want %d", k, KindBlendComposite)
	}
	if m := math.Float32frombits(compInst.KindAndPadding[3]); m != float32(backend.BlendMultiply) {
		t.Errorf("blend mode = %g, want %d", m, backend.BlendMultiply)
	}
}

func TestColorGlyph(t *testing.T) {
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 40, Height: 40}, 1)
	s.DrawGlyphs(backend.Glyph{
		Bounds:  bounds(4, 4, 16, 16),
		Color:   backend.Color{R: 0.2, G: 0.4, B: 0.6, A: 0.5},
		IsColor: true,
		Region:  backend.TextureRegion{Format: backend.FormatRGBA8, Page: 1},
	})

	var b Batcher
	b.Build(s)
	got := b.Instances[0]
	if got.KindAndPadding[0] != KindImage {
		t.Errorf("color glyph kind = %d, want KindImage (%d)", got.KindAndPadding[0], KindImage)
	}
	if got.Color != [4]float32{1, 1, 1, 0.5} {
		t.Errorf("color glyph tint = %v, want [1 1 1 0.5]", got.Color)
	}
}

func TestInstanceLayout(t *testing.T) {
	const wantSize = 176
	if got := unsafe.Sizeof(Instance{}); got != wantSize {
		t.Fatalf("Instance is %d bytes, GPU shaders expect %d", got, wantSize)
	}
	if got := unsafe.Offsetof(Instance{}.KindAndPadding); got != 160 {
		t.Fatalf("Instance.KindAndPadding sits at offset %d, shaders expect 160", got)
	}

	inst := reflect.TypeFor[Instance]()
	for i := range inst.NumField() {
		field := inst.Field(i)
		if field.Type.Size() != 16 {
			t.Errorf("Instance.%s is %d bytes, want 16", field.Name, field.Type.Size())
		}
		if want := uintptr(i) * 16; field.Offset != want {
			t.Errorf("Instance.%s at offset %d, want %d", field.Name, field.Offset, want)
		}
	}

	if got := unsafe.Sizeof(ViewportUniform{}); got != 16 {
		t.Fatalf("ViewportUniform is %d bytes, shaders expect 16", got)
	}
	if got := unsafe.Offsetof(ViewportUniform{}.Scale); got != 8 {
		t.Fatalf("ViewportUniform.Scale sits at offset %d, shaders expect 8", got)
	}
}

func TestBatcherAllocations(t *testing.T) {
	s := mixedScene()
	var b Batcher
	if n := testing.AllocsPerRun(100, func() { b.Build(s) }); n != 0 {
		t.Fatalf("warm Batcher.Build allocated %g times", n)
	}
	fb := Batcher{FloatTail: true}
	if n := testing.AllocsPerRun(100, func() { fb.Build(s) }); n != 0 {
		t.Fatalf("warm FloatTail Batcher.Build allocated %g times", n)
	}
}

func TestBatcherEffects(t *testing.T) {
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 100, Height: 80}, 1)
	s.DrawRect(backend.Rect{Bounds: bounds(0, 0, 100, 80)})
	s.DrawBackdropFilter(backend.BackdropFilter{
		Bounds:     bounds(10, 10, 40, 30),
		BlurRadius: 4,
		Matrix:     blend.Invert(1),
		HasMatrix:  true,
	})
	s.PushBlend(backend.BlendMultiply)
	s.DrawRect(backend.Rect{Bounds: bounds(15, 15, 20, 20)})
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
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 1000, Height: 800}, 1)
	s.DrawRect(backend.Rect{Bounds: bounds(0, 0, 1000, 800)})

	// Matrix-only backdrop filter: copy covers [200..300] x [150..210] ± 1px.
	s.DrawBackdropFilter(backend.BackdropFilter{
		Bounds:    bounds(200, 150, 100, 60),
		Matrix:    blend.Grayscale(1),
		HasMatrix: true,
	})

	// Blur backdrop filter (blur=4 => pad=13): copy covers [400..500]±13 x [300..350]±13.
	s.DrawBackdropFilter(backend.BackdropFilter{
		Bounds:     bounds(400, 300, 100, 50),
		BlurRadius: 4,
	})

	// Nested blend layers: inner propagates its union bounds to outer.
	s.PushBlend(backend.BlendScreen)
	s.DrawRect(backend.Rect{Bounds: bounds(100, 100, 40, 20)})
	s.PushBlend(backend.BlendMultiply)
	s.DrawRect(backend.Rect{Bounds: bounds(150, 110, 30, 50)})
	s.PopBlend()
	s.PopBlend()

	// Empty blend layer should be elided completely.
	s.PushBlend(backend.BlendOverlay)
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

func BenchmarkBatcher(b *testing.B) {
	s := mixedScene()
	var batcher Batcher
	batcher.Build(s)
	b.ReportAllocs()
	for b.Loop() {
		batcher.Build(s)
	}
}

func BenchmarkBatcherFloatTail(b *testing.B) {
	s := mixedScene()
	batcher := Batcher{FloatTail: true}
	batcher.Build(s)
	b.ReportAllocs()
	for b.Loop() {
		batcher.Build(s)
	}
}
