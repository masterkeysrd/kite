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
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

var (
	bounds     = gputest.Rect
	mixedScene = gputest.MixedScene
	testAtlas  = sceneAtlas()
	maskID     = backend.GlyphTextureID(1, 2, 0)
	imageID    = backend.ImageTextureID(3)
)

func sceneAtlas() *gpu.DeviceAtlas {
	a := gpu.NewDeviceAtlas(16)
	a.Apply(gputest.MixedScene())
	return a
}

func TestBatcherDropsUnknownTextures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		atlas *gpu.DeviceAtlas
		want  []uint32
	}{
		{"unopened", nil, nil},
		{"empty", gpu.NewDeviceAtlas(16), nil},
		{"mixed", testAtlas, []uint32{KindGlyph, KindImage}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := backend.NewDisplayList()
			s.SetViewport(geom.Size{Width: 10, Height: 10}, 1)
			box := bounds(0, 0, 5, 5)
			s.DrawGlyphs(
				backend.Glyph{Bounds: box, Texture: backend.GlyphTextureID(9, 9, 9)},
				backend.Glyph{Bounds: box, Texture: maskID},
			)
			s.DrawImage(backend.Image{Bounds: box, Texture: backend.ImageTextureID(9)})
			s.DrawImage(backend.Image{Bounds: box, Texture: imageID})
			var b Batcher
			b.Build(s, tc.atlas)
			var got []uint32
			for _, inst := range b.Instances {
				got = append(got, inst.KindAndPadding[0])
			}
			if !slices.Equal(got, tc.want) || len(b.Batches) != len(tc.want) {
				t.Fatalf("kinds %v, batches %+v, want %v", got, b.Batches, tc.want)
			}
		})
	}
}

func TestBatcher(t *testing.T) {
	var b Batcher
	b.Build(mixedScene(), testAtlas)

	wantBatches := []DrawBatch{
		{First: 0, Count: 5, Format: backend.FormatR8, Page: 0, Textured: true},
		{First: 5, Count: 1, Format: backend.FormatR8, Page: 1, Textured: true},
		{First: 6, Count: 1, Format: backend.FormatRGBA8, Page: 2, Textured: true},
	}
	if !slices.Equal(b.Batches, wantBatches) {
		t.Fatalf("batches = %+v, want %+v", b.Batches, wantBatches)
	}

	shadow := b.Instances[0]
	if shadow.Box != [4]float32{5, 7, 20, 30} || shadow.Bounds != [4]float32{1, 4, 34, 44} {
		t.Errorf("shadow box %v, expanded bounds %v", shadow.Box, shadow.Bounds)
	}

	type clipTest struct {
		rect, round1 [4]float32
		radius1      float32
		round2       [4]float32
		radius2      float32
	}
	viewport := [4]float32{0, 0, 100, 80}
	parentShape := [4]float32{2, 4, 24, 20}
	childShape := [4]float32{12, 14, 24, 20}
	none := clipTest{viewport, viewport, 0, Unbounded, 0}
	inParent := clipTest{parentShape, parentShape, 3, Unbounded, 0}
	inChild := clipTest{[4]float32{12, 14, 14, 10}, childShape, 1, parentShape, 3}
	wantInstances := []struct {
		kind uint32
		clip clipTest
	}{
		{KindShadow, none},
		{KindQuad, inParent},
		{KindGlyph, inChild},
		{KindGlyph, inChild},
		{KindQuad, inParent},
		{KindGlyph, inParent},
		{KindImage, none},
	}
	for idx, want := range wantInstances {
		i := b.Instances[idx]
		got := clipTest{
			i.ClipRect, i.ClipBounds, i.ClipRadii[0], i.Clip2Bounds, i.Clip2Radii[0],
		}
		if i.KindAndPadding[0] != want.kind || got != want.clip {
			t.Errorf("instance %d: kind %d, clip %+v; want kind %d, clip %+v",
				idx, i.KindAndPadding[0], got, want.kind, want.clip)
		}
	}
	if b.Effects || b.CopyIndex != -1 {
		t.Errorf("a scene without effects reports Effects = %v, CopyIndex = %d", b.Effects, b.CopyIndex)
	}
}

func TestFloatTailEncoding(t *testing.T) {
	b := Batcher{FloatTail: true}
	b.Build(mixedScene(), testAtlas)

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
	layer := s.Layer(backend.LayerOptions{Blend: backend.BlendMultiply, Transparency: 0.25})
	layer.DrawRect(backend.Rect{Bounds: bounds(15, 15, 20, 20)})

	b.Build(s, testAtlas)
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
	if tr := math.Float32frombits(compInst.KindAndPadding[2]); tr != 0.25 {
		t.Errorf("layer transparency = %g, want 0.25", tr)
	}
}

func TestColorGlyph(t *testing.T) {
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 40, Height: 40}, 1)
	s.DrawGlyphs(backend.Glyph{
		Bounds:  bounds(4, 4, 16, 16),
		Color:   backend.Color{R: 0.2, G: 0.4, B: 0.6, A: 0.5},
		IsColor: true,
		Texture: imageID,
	})

	var b Batcher
	b.Build(s, testAtlas)
	got := b.Instances[0]
	if got.KindAndPadding[0] != KindImage {
		t.Errorf("color glyph kind = %d, want KindImage (%d)", got.KindAndPadding[0], KindImage)
	}
	if got.Color != [4]float32{1, 1, 1, 0.5} {
		t.Errorf("color glyph tint = %v, want [1 1 1 0.5]", got.Color)
	}
}

func TestInstanceLayout(t *testing.T) {
	const wantSize = 224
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
	if n := testing.AllocsPerRun(100, func() { b.Build(s, testAtlas) }); n != 0 {
		t.Fatalf("warm Batcher.Build allocated %g times", n)
	}
	fb := Batcher{FloatTail: true}
	if n := testing.AllocsPerRun(100, func() { fb.Build(s, testAtlas) }); n != 0 {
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
	layer := s.Layer(backend.LayerOptions{Blend: backend.BlendMultiply})
	layer.DrawRect(backend.Rect{Bounds: bounds(15, 15, 20, 20)})

	var b Batcher
	batches := b.Build(s, testAtlas)
	if len(batches) != 2 {
		t.Fatalf("batches = %d, want 2", len(batches))
	}
	wantSteps := []StepKind{StepDraw, StepBackdropFilter, StepPushLayer, StepDraw, StepPopLayer}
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
	outerLayer := s.Layer(backend.LayerOptions{Blend: backend.BlendScreen})
	outerLayer.DrawRect(backend.Rect{Bounds: bounds(100, 100, 40, 20)})
	innerLayer := outerLayer.Layer(backend.LayerOptions{Blend: backend.BlendMultiply})
	innerLayer.DrawRect(backend.Rect{Bounds: bounds(150, 110, 30, 50)})

	// An empty layer records nothing and so is elided completely.
	s.Layer(backend.LayerOptions{Blend: backend.BlendOverlay})

	var b Batcher
	b.Build(s, testAtlas)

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
		case StepPopLayer:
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

func TestBatcherLayerPaths(t *testing.T) {
	white := backend.Color{R: 1, G: 1, B: 1, A: 1}
	box := func(x float32) backend.Rect {
		return backend.Rect{Bounds: bounds(x, 0, 10, 10), Background: white, BorderColor: white}
	}
	half := backend.LayerOptions{Transparency: 0.5}
	for _, tc := range []struct {
		name      string
		draw      func(s *backend.DisplayList)
		steps     []StepKind
		effects   bool
		wantAlpha []float32
	}{
		{"no effect layer is no group", func(s *backend.DisplayList) {
			l := s.Layer(backend.LayerOptions{})
			l.DrawRect(box(0))
			l.DrawRect(box(20))
		}, []StepKind{StepDraw}, false, []float32{1, 1}},
		{"single item folds transparency", func(s *backend.DisplayList) {
			s.Layer(half).DrawRect(box(0))
		}, []StepKind{StepDraw}, false, []float32{0.5}},
		{"single glyph run folds", func(s *backend.DisplayList) {
			s.Layer(half).DrawGlyphs(
				backend.Glyph{Bounds: bounds(0, 0, 4, 4), Texture: maskID, Color: white},
				backend.Glyph{Bounds: bounds(5, 0, 4, 4), Texture: maskID, Color: white},
			)
		}, []StepKind{StepDraw}, false, []float32{0.5, 0.5}},
		{"nested single item folds both", func(s *backend.DisplayList) {
			s.Layer(half).Layer(half).DrawRect(box(0))
		}, []StepKind{StepDraw}, false, []float32{0.25}},
		{"folded layer leaves siblings alone", func(s *backend.DisplayList) {
			s.Layer(half).DrawRect(box(0))
			s.DrawRect(box(20))
		}, []StepKind{StepDraw}, false, []float32{0.5, 1}},
		{"overlapping items composite once", func(s *backend.DisplayList) {
			l := s.Layer(half)
			l.DrawRect(box(0))
			l.DrawRect(box(5))
		}, []StepKind{StepPushLayer, StepDraw, StepPopLayer}, true, []float32{1, 1}},
		{"group after a plain draw", func(s *backend.DisplayList) {
			s.DrawRect(box(30))
			l := s.Layer(half)
			l.DrawRect(box(0))
			l.DrawRect(box(5))
		}, []StepKind{StepDraw, StepPushLayer, StepDraw, StepPopLayer}, true, []float32{1, 1, 1}},
		{"single item with blend mode is a group", func(s *backend.DisplayList) {
			s.Layer(backend.LayerOptions{Blend: backend.BlendMultiply}).DrawRect(box(0))
		}, []StepKind{StepPushLayer, StepDraw, StepPopLayer}, true, []float32{1}},
		{"single backdrop filter is a group", func(s *backend.DisplayList) {
			s.Layer(half).DrawBackdropFilter(backend.BackdropFilter{
				Bounds:     bounds(0, 0, 10, 10),
				BlurRadius: 2,
			})
		}, []StepKind{StepPushLayer, StepBackdropFilter, StepPopLayer}, true, nil},
		{"nested groups", func(s *backend.DisplayList) {
			outer := s.Layer(half)
			outer.DrawRect(box(0))
			inner := outer.Layer(half)
			inner.DrawRect(box(5))
			inner.DrawRect(box(8))
		}, []StepKind{
			StepPushLayer, StepDraw, StepPushLayer, StepDraw, StepPopLayer, StepPopLayer,
		}, true, []float32{1, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := backend.NewDisplayList()
			s.SetViewport(geom.Size{Width: 100, Height: 80}, 1)
			tc.draw(s)
			var b Batcher
			b.Build(s, testAtlas)
			var got []StepKind
			for _, st := range b.Steps {
				got = append(got, st.Kind)
			}
			if !slices.Equal(got, tc.steps) {
				t.Fatalf("steps = %v, want %v", got, tc.steps)
			}
			if b.Effects != tc.effects {
				t.Fatalf("Effects = %v, want %v", b.Effects, tc.effects)
			}
			var alpha []float32
			for _, i := range b.Instances {
				k := i.KindAndPadding[0]
				if k == KindQuad || k == KindGlyph {
					alpha = append(alpha, i.Color[3])
				}
			}
			if !slices.Equal(alpha, tc.wantAlpha) {
				t.Fatalf("instance alpha = %v, want %v", alpha, tc.wantAlpha)
			}
		})
	}
}

func TestBatcherImageTransparency(t *testing.T) {
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 40, Height: 40}, 1)
	white := backend.Color{R: 1, G: 1, B: 1, A: 1}
	s.DrawImage(backend.Image{Bounds: bounds(0, 0, 8, 8), Texture: imageID,
		Tint: white, Transparency: 0.25})
	s.Layer(backend.LayerOptions{Transparency: 0.5}).DrawImage(
		backend.Image{Bounds: bounds(8, 0, 8, 8), Texture: imageID,
			Tint: white, Transparency: 0.5},
	)
	var b Batcher
	b.Build(s, testAtlas)
	if got := b.Instances[0].Color[3]; got != 0.75 {
		t.Errorf("image alpha = %v, want 0.75", got)
	}
	if got := b.Instances[1].Color[3]; got != 0.25 {
		t.Errorf("image alpha inside layer = %v, want 0.25", got)
	}
}

func TestBatcherLayerAllocations(t *testing.T) {
	s := backend.NewDisplayList()
	s.SetViewport(geom.Size{Width: 100, Height: 80}, 1)
	for i := range 4 {
		x := float32(i * 20)
		l := s.Clip(bounds(x, 0, 20, 20), backend.UniformRadii(2)).
			Layer(backend.LayerOptions{Transparency: 0.5})
		l.DrawRect(backend.Rect{Bounds: bounds(x, 0, 10, 10)})
		l.DrawRect(backend.Rect{Bounds: bounds(x+5, 5, 10, 10)})
	}
	s.Layer(backend.LayerOptions{Transparency: 0.5}).DrawRect(
		backend.Rect{Bounds: bounds(0, 40, 10, 10)},
	)
	var b Batcher
	if n := testing.AllocsPerRun(100, func() { b.Build(s, testAtlas) }); n != 0 {
		t.Fatalf("warm Batcher.Build with layers allocated %g times", n)
	}
}

func BenchmarkBatcher(b *testing.B) {
	s := mixedScene()
	var batcher Batcher
	batcher.Build(s, testAtlas)
	b.ReportAllocs()
	for b.Loop() {
		batcher.Build(s, testAtlas)
	}
}

func BenchmarkBatcherFloatTail(b *testing.B) {
	s := mixedScene()
	batcher := Batcher{FloatTail: true}
	batcher.Build(s, testAtlas)
	b.ReportAllocs()
	for b.Loop() {
		batcher.Build(s, testAtlas)
	}
}
