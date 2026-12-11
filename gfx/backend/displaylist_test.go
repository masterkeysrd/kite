package backend

import (
	"math"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
)

func rect(x, y, w, h float32) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
}

type itemRef struct {
	kind         ItemKind
	index, count uint32
}

func order(l *DisplayList) []itemRef {
	var out []itemRef
	for _, it := range l.items {
		out = append(out, itemRef(it))
	}
	return out
}

func kinds(l *DisplayList) []ItemKind {
	var out []ItemKind
	for it := range l.Items() {
		out = append(out, it.Kind())
	}
	return out
}

func TestClipStack(t *testing.T) {
	outer := rect(2, 3, 10, 10)
	for _, tc := range []struct {
		name        string
		inner, want geom.Rect
		radius      float32
	}{
		{"contained", rect(4, 5, 4, 6), rect(4, 5, 4, 6), 2},
		{"partial", rect(10, 11, 8, 8), rect(10, 11, 2, 2), 1},
		{"disjoint", rect(15, 16, 1, 1), geom.Rect{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewDisplayList()
			s.PushClip(outer, UniformRadii(3))
			s.PushClip(tc.inner, UniformRadii(8))
			want := Clip{Bounds: tc.want, Radii: UniformRadii(tc.radius)}
			if got, ok := s.currentClip(); !ok || got != want {
				t.Fatalf("inner clip = %+v, present = %v", got, ok)
			}
			s.PopClip()
			wantOuter := Clip{Bounds: outer, Radii: UniformRadii(3)}
			if got, ok := s.currentClip(); !ok || got != wantOuter {
				t.Fatalf("restored clip = %+v, present = %v", got, ok)
			}
			s.PopClip()
			s.PopClip()
			if _, ok := s.currentClip(); ok || s.Len() != 4 {
				t.Fatal("popping empty stack changed list")
			}
		})
	}
}

func TestSubmissionOrder(t *testing.T) {
	s := NewDisplayList()
	box := rect(0, 0, 4, 4)
	s.PushClip(rect(0, 0, 30, 20), CornerRadii{})
	s.DrawShadow(Shadow{Bounds: box})
	s.DrawRect(Rect{Bounds: box})
	s.DrawGlyphs(Glyph{}, Glyph{})
	s.DrawImage(Image{Bounds: box})
	s.DrawGlyphs()
	s.DrawGlyphs(Glyph{})
	s.DrawRect(Rect{Bounds: box})
	s.PopClip()
	want := []itemRef{
		{ItemPushClip, 0, 1},
		{ItemShadow, 0, 1},
		{ItemRect, 0, 1},
		{ItemGlyphs, 0, 2},
		{ItemImage, 0, 1},
		{ItemGlyphs, 2, 1},
		{ItemRect, 1, 1},
		{ItemPopClip, 0, 0},
	}
	if got := order(s); !slices.Equal(got, want) {
		t.Fatalf("items = %v, want %v", got, want)
	}
}

func TestDrawingDropsInvalidInput(t *testing.T) {
	nan := float32(math.NaN())
	box := rect(0, 0, 4, 4)
	for _, tc := range []struct {
		name string
		draw func(*DisplayList)
		want []ItemKind
	}{
		{"zero width rect", func(l *DisplayList) { l.DrawRect(Rect{Bounds: rect(0, 0, 0, 4)}) }, nil},
		{"zero height rect", func(l *DisplayList) { l.DrawRect(Rect{Bounds: rect(0, 0, 4, 0)}) }, nil},
		{"inverted rect", func(l *DisplayList) { l.DrawRect(Rect{Bounds: rect(0, 0, -4, 4)}) }, nil},
		{"nan rect", func(l *DisplayList) { l.DrawRect(Rect{Bounds: rect(0, 0, nan, 4)}) }, nil},
		{"valid rect", func(l *DisplayList) { l.DrawRect(Rect{Bounds: box}) }, []ItemKind{ItemRect}},
		{"empty image", func(l *DisplayList) { l.DrawImage(Image{}) }, nil},
		{"inverted image", func(l *DisplayList) { l.DrawImage(Image{Bounds: rect(0, 0, 4, -1)}) }, nil},
		{"valid image", func(l *DisplayList) { l.DrawImage(Image{Bounds: box}) }, []ItemKind{ItemImage}},
		{"empty filter", func(l *DisplayList) { l.DrawBackdropFilter(BackdropFilter{}) }, nil},
		{"inverted filter", func(l *DisplayList) {
			l.DrawBackdropFilter(BackdropFilter{Bounds: rect(0, 0, -4, 4)})
		}, nil},
		{"valid filter", func(l *DisplayList) {
			l.DrawBackdropFilter(BackdropFilter{Bounds: box})
		}, []ItemKind{ItemBackdropFilter}},
		{"empty shadow", func(l *DisplayList) { l.DrawShadow(Shadow{}) }, nil},
		{"inverted shadow", func(l *DisplayList) {
			l.DrawShadow(Shadow{Bounds: rect(0, 0, -4, 4), SpreadRadius: 2})
		}, nil},
		{"empty shadow with spread", func(l *DisplayList) {
			l.DrawShadow(Shadow{SpreadRadius: 2})
		}, []ItemKind{ItemShadow}},
		{"valid shadow", func(l *DisplayList) { l.DrawShadow(Shadow{Bounds: box}) }, []ItemKind{ItemShadow}},
		{"zero length glyph run", func(l *DisplayList) { l.DrawGlyphs() }, nil},
		{"nil glyph run", func(l *DisplayList) { l.DrawGlyphs([]Glyph(nil)...) }, nil},
		{"glyph run", func(l *DisplayList) { l.DrawGlyphs(Glyph{}) }, []ItemKind{ItemGlyphs}},
		{"unknown blend", func(l *DisplayList) { l.PushBlend(BlendExclusion + 1) }, nil},
		{"unknown blend max", func(l *DisplayList) { l.PushBlend(255) }, nil},
		{"known blend", func(l *DisplayList) { l.PushBlend(BlendExclusion) }, []ItemKind{ItemPushBlend}},
		{"unbalanced pop clip", func(l *DisplayList) { l.PopClip() }, nil},
		{"unbalanced pop blend", func(l *DisplayList) { l.PopBlend() }, nil},
		{"pop after unknown blend", func(l *DisplayList) {
			l.PushBlend(200)
			l.PopBlend()
		}, nil},
		{"extra pop after balanced pair", func(l *DisplayList) {
			l.PushClip(box, CornerRadii{})
			l.PopClip()
			l.PopClip()
			l.PushBlend(BlendScreen)
			l.PopBlend()
			l.PopBlend()
		}, []ItemKind{ItemPushClip, ItemPopClip, ItemPushBlend, ItemPopBlend}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewDisplayList()
			tc.draw(s)
			if got := kinds(s); !slices.Equal(got, tc.want) {
				t.Fatalf("recorded kinds = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestItemAccessors(t *testing.T) {
	s := NewDisplayList()
	r := Rect{Bounds: rect(1, 2, 3, 4), Background: Color{R: 1, A: 1}}
	g1 := Glyph{Bounds: rect(0, 0, 1, 1)}
	g2 := Glyph{Bounds: rect(2, 0, 1, 1), IsColor: true}
	s.DrawRect(r)
	s.DrawGlyphs(g1, g2)
	s.DrawRect(Rect{Bounds: rect(0, 0, 1, 1)})
	var rects int
	var run []Glyph
	for it := range s.Items() {
		switch it.Kind() {
		case ItemRect:
			if rects == 0 && it.Rect() != r {
				t.Fatalf("first rect = %+v, want %+v", it.Rect(), r)
			}
			rects++
		case ItemGlyphs:
			run = it.Glyphs()
		}
	}
	if rects != 2 || !slices.Equal(run, []Glyph{g1, g2}) {
		t.Fatalf("rects = %d, run = %+v", rects, run)
	}
}

func TestItemAccessorOfOtherKindPanics(t *testing.T) {
	s := NewDisplayList()
	s.DrawRect(Rect{Bounds: rect(0, 0, 1, 1)})
	defer func() {
		if recover() == nil {
			t.Fatal("Glyphs on a rect item did not panic")
		}
	}()
	for it := range s.Items() {
		_ = it.Glyphs()
	}
}

func TestItemsStopsEarly(t *testing.T) {
	s := NewDisplayList()
	s.DrawRect(Rect{Bounds: rect(0, 0, 1, 1)})
	s.DrawRect(Rect{Bounds: rect(0, 0, 1, 1)})
	n := 0
	for range s.Items() {
		n++
		break
	}
	if n != 1 {
		t.Fatalf("visited %d items after break", n)
	}
}

func TestResetReusesFrameStorage(t *testing.T) {
	list := NewDisplayList()
	list.SetViewport(geom.Size{Width: 800, Height: 600}, -1)
	drawFrame(list)
	list.Reset()
	if _, active := list.currentClip(); active || list.Len() != 0 || list.HasEffects() {
		t.Fatal("reset retained frame data")
	}
	if size, scale := list.Viewport(); scale != 1 || size.Width != 800 {
		t.Fatal("reset changed viewport settings")
	}
	allocs := testing.AllocsPerRun(10, func() { list.Reset(); drawFrame(list) })
	if allocs != 0 {
		t.Fatalf("warmed frame allocated %v times", allocs)
	}
}

func TestBackdropAndBlendItems(t *testing.T) {
	s := NewDisplayList()
	if s.HasEffects() {
		t.Fatal("empty list should not report HasEffects")
	}
	mat := [20]float32{1.2, 0, 0, 0, 0, 0, 1.2, 0, 0, 0, 0, 0, 1.2, 0, 0, 0, 0, 0, 1, 0}
	s.DrawBackdropFilter(BackdropFilter{
		Bounds:      rect(1, 2, 30, 40),
		CornerRadii: UniformRadii(4),
		BlurRadius:  6,
		Matrix:      mat,
		HasMatrix:   true,
	})
	s.PushBlend(BlendMultiply)
	s.DrawRect(Rect{Bounds: rect(5, 6, 10, 10)})
	s.PopBlend()
	s.PopBlend()

	if !s.HasEffects() {
		t.Fatal("list with effects must report HasEffects")
	}
	want := []ItemKind{ItemBackdropFilter, ItemPushBlend, ItemRect, ItemPopBlend}
	if got := kinds(s); !slices.Equal(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	for it := range s.Items() {
		switch it.Kind() {
		case ItemBackdropFilter:
			if it.BackdropFilter().Matrix != mat {
				t.Fatalf("filter = %+v", it.BackdropFilter())
			}
		case ItemPushBlend:
			if it.Blend() != BlendMultiply {
				t.Fatalf("blend = %v", it.Blend())
			}
		}
	}

	s.Reset()
	if s.HasEffects() || s.Len() != 0 {
		t.Fatal("Reset retained backdrop filters or blends")
	}
}

func drawFrame(list *DisplayList) {
	foreground := RGBA8(255, 255, 255, 255)
	for row := range 100 {
		bounds := rect(0, float32(row*24), 320, 24)
		list.PushClip(bounds, UniformRadii(2))
		list.DrawShadow(Shadow{
			Bounds:     bounds,
			BlurRadius: 2,
			Color:      RGBA8(0, 0, 0, 64),
		})
		list.DrawRect(Rect{Bounds: bounds, Background: RGBA8(16, 32, 64, 255)})
		list.DrawImage(Image{
			Bounds:  rect(2, bounds.Origin.Y, 16, 16),
			Opacity: 1,
			Tint:    foreground,
		})
		var label [7]Glyph
		for i := range label {
			label[i] = Glyph{
				Bounds: rect(float32(24+i*8), bounds.Origin.Y, 8, 16),
				Region: TextureRegion{X: uint16(i * 8), Width: 8, Height: 16},
				Color:  foreground,
			}
		}
		list.DrawGlyphs(label[:]...)
		list.PopClip()
	}
}

func BenchmarkDisplayList1000Primitives(b *testing.B) {
	list := NewDisplayList()
	drawFrame(list)
	b.ReportAllocs()
	for b.Loop() {
		list.Reset()
		drawFrame(list)
	}
}

func BenchmarkDisplayListItems(b *testing.B) {
	list := NewDisplayList()
	drawFrame(list)
	b.ReportAllocs()
	for b.Loop() {
		n := 0
		for it := range list.Items() {
			if it.Kind() == ItemGlyphs {
				n += len(it.Glyphs())
			}
		}
		if n == 0 {
			b.Fatal("no glyphs read back")
		}
	}
}
