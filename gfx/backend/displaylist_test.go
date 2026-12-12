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

func kinds(l *DisplayList) []ItemKind {
	var out []ItemKind
	for it := range l.Items() {
		out = append(out, it.Kind())
	}
	return out
}

func itemClips(l *DisplayList) []ClipID {
	var out []ClipID
	for it := range l.Items() {
		out = append(out, it.Clip())
	}
	return out
}

func roundedTopLeft(l *DisplayList, id ClipID) []float32 {
	var out []float32
	for c := range l.RoundedClips(id) {
		out = append(out, c.Radii.TopLeft)
	}
	return out
}

func probe(s Surface) { s.DrawRect(Rect{Bounds: rect(0, 0, 500, 500)}) }

func TestClipChains(t *testing.T) {
	nan := float32(math.NaN())
	for _, tc := range []struct {
		name    string
		build   func(Surface) Surface
		bounds  geom.Rect
		rounded []float32
		dropped bool
	}{
		{"square contained", func(s Surface) Surface {
			return s.Clip(rect(2, 3, 10, 10), CornerRadii{}).Clip(rect(4, 5, 4, 6), CornerRadii{})
		}, rect(4, 5, 4, 6), nil, false},
		{"square partial", func(s Surface) Surface {
			return s.Clip(rect(2, 3, 10, 10), CornerRadii{}).Clip(rect(10, 11, 8, 8), CornerRadii{})
		}, rect(10, 11, 2, 2), nil, false},
		{"square disjoint", func(s Surface) Surface {
			return s.Clip(rect(2, 3, 10, 10), CornerRadii{}).Clip(rect(15, 16, 1, 1), CornerRadii{})
		}, geom.Rect{}, nil, true},
		{"rounded folded into parent", func(s Surface) Surface {
			return s.Clip(rect(0, 0, 100, 100), CornerRadii{}).
				Clip(rect(-50, -50, 200, 200), UniformRadii(10))
		}, rect(0, 0, 100, 100), nil, false},
		{"single rounded", func(s Surface) Surface {
			return s.Clip(rect(0, 0, 100, 100), UniformRadii(10))
		}, rect(0, 0, 100, 100), []float32{10}, false},
		{"rounded in square kept", func(s Surface) Surface {
			return s.Clip(rect(0, 0, 100, 100), CornerRadii{}).
				Clip(rect(20, 20, 30, 30), UniformRadii(4))
		}, rect(20, 20, 30, 30), []float32{4}, false},
		{"two rounded kept", func(s Surface) Surface {
			return s.Clip(rect(0, 0, 100, 100), UniformRadii(10)).
				Clip(rect(10, 10, 50, 50), UniformRadii(5))
		}, rect(10, 10, 50, 50), []float32{5, 10}, false},
		{"radii clamped", func(s Surface) Surface {
			return s.Clip(rect(0, 0, 10, 4), UniformRadii(50))
		}, rect(0, 0, 10, 4), []float32{2}, false},
		{"nan radii", func(s Surface) Surface {
			return s.Clip(rect(0, 0, 10, 4), UniformRadii(nan))
		}, rect(0, 0, 10, 4), nil, false},
		{"nan bounds", func(s Surface) Surface {
			return s.Clip(rect(0, 0, nan, 4), CornerRadii{})
		}, geom.Rect{}, nil, true},
		{"nan origin", func(s Surface) Surface {
			return s.Clip(rect(nan, 0, 4, 4), CornerRadii{})
		}, geom.Rect{}, nil, true},
		{"inverted", func(s Surface) Surface {
			return s.Clip(rect(0, 0, -4, 4), CornerRadii{})
		}, geom.Rect{}, nil, true},
		{"zero size", func(s Surface) Surface {
			return s.Clip(rect(0, 0, 0, 4), CornerRadii{})
		}, geom.Rect{}, nil, true},
		{"under empty", func(s Surface) Surface {
			return s.Clip(rect(0, 0, -1, 4), CornerRadii{}).
				Clip(rect(0, 0, 10, 10), UniformRadii(3))
		}, geom.Rect{}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list := NewDisplayList()
			sub := tc.build(list)
			if got := sub.Bounds(); got != tc.bounds {
				t.Fatalf("Bounds() = %+v, want %+v", got, tc.bounds)
			}
			probe(sub)
			if tc.dropped {
				if list.Len() != 0 {
					t.Fatalf("draw through empty clip recorded %d items", list.Len())
				}
				return
			}
			clips := itemClips(list)
			if len(clips) != 1 {
				t.Fatalf("recorded %d items, want 1", len(clips))
			}
			if got := list.ClipBounds(clips[0]); got != tc.bounds {
				t.Fatalf("ClipBounds = %+v, want %+v", got, tc.bounds)
			}
			if got := roundedTopLeft(list, clips[0]); !slices.Equal(got, tc.rounded) {
				t.Fatalf("rounded clips = %v, want %v", got, tc.rounded)
			}
		})
	}
}

func TestRootBoundsIsViewport(t *testing.T) {
	list := NewDisplayList()
	list.SetViewport(geom.Size{Width: 80, Height: 40}, 2)
	want := rect(0, 0, 80, 40)
	if list.Bounds() != want || list.ClipBounds(NoClip) != want {
		t.Fatalf("Bounds() = %+v, ClipBounds = %+v", list.Bounds(), list.ClipBounds(NoClip))
	}
	if got := list.ClipBounds(ClipID(99)); got != (geom.Rect{}) {
		t.Fatalf("unknown clip bounds = %+v", got)
	}
}

func TestSquareClipThatChangesNothingKeepsClipID(t *testing.T) {
	list := NewDisplayList()
	outer := list.Clip(rect(0, 0, 10, 10), CornerRadii{})
	inner := outer.Clip(rect(-5, -5, 40, 40), CornerRadii{})
	probe(outer)
	probe(inner)
	if clips := itemClips(list); clips[0] != clips[1] {
		t.Fatalf("clip IDs differ for the same clip: %v", clips)
	}
}

func TestSubmissionOrderAcrossSurfaces(t *testing.T) {
	list := NewDisplayList()
	box := rect(0, 0, 4, 4)
	clipped := list.Clip(rect(0, 0, 30, 20), CornerRadii{})
	nested := clipped.Clip(rect(1, 1, 10, 10), UniformRadii(2))
	list.DrawRect(Rect{Bounds: box})
	clipped.DrawShadow(Shadow{Bounds: box})
	nested.DrawGlyphs(Glyph{}, Glyph{})
	list.DrawImage(Image{Bounds: box})
	clipped.DrawRect(Rect{Bounds: box})
	nested.DrawBackdropFilter(BackdropFilter{Bounds: box})

	wantKinds := []ItemKind{
		ItemRect, ItemShadow, ItemGlyphs, ItemImage, ItemRect, ItemBackdropFilter,
	}
	if got := kinds(list); !slices.Equal(got, wantKinds) {
		t.Fatalf("kinds = %v, want %v", got, wantKinds)
	}
	clips := itemClips(list)
	if clips[0] != NoClip || clips[3] != NoClip {
		t.Fatalf("root draws carry clips: %v", clips)
	}
	if clips[1] != clips[4] || clips[1] == NoClip {
		t.Fatalf("clipped draws disagree: %v", clips)
	}
	if clips[2] != clips[5] || clips[2] == clips[1] {
		t.Fatalf("nested draws disagree: %v", clips)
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
		{"through empty clip", func(l *DisplayList) {
			c := l.Clip(rect(0, 0, nan, 1), CornerRadii{})
			c.DrawRect(Rect{Bounds: box})
			c.DrawGlyphs(Glyph{})
			c.DrawImage(Image{Bounds: box})
			c.DrawShadow(Shadow{Bounds: box})
			c.DrawBackdropFilter(BackdropFilter{Bounds: box})
		}, nil},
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

func TestLayerLifetime(t *testing.T) {
	half := LayerOptions{Transparency: 0.5}
	for _, tc := range []struct {
		name  string
		draw  func(root *DisplayList)
		depth []int
	}{
		{"parent draw ends layer", func(root *DisplayList) {
			l := root.Layer(half)
			probe(l)
			probe(root)
			probe(l)
		}, []int{1, 0}},
		{"sibling draw ends layer", func(root *DisplayList) {
			a, b := root.Layer(half), root.Layer(half)
			probe(a)
			probe(b)
			probe(a)
		}, []int{1, 1}},
		{"layer created before parent draw is ended by it", func(root *DisplayList) {
			l := root.Layer(half)
			probe(root)
			probe(l)
		}, []int{0}},
		{"child layer ends when parent draws again", func(root *DisplayList) {
			a := root.Layer(half)
			b := a.Layer(half)
			probe(b)
			probe(a)
			probe(b)
			probe(a)
		}, []int{2, 1, 1}},
		{"clip of ended layer drops", func(root *DisplayList) {
			l := root.Layer(half)
			probe(l)
			probe(root)
			probe(l.Clip(rect(0, 0, 10, 10), CornerRadii{}))
			probe(l.Layer(half))
		}, []int{1, 0}},
		{"layer on clip keeps drawing through it", func(root *DisplayList) {
			l := root.Clip(rect(0, 0, 10, 10), CornerRadii{}).Layer(half)
			probe(l)
			probe(l.Clip(rect(1, 1, 4, 4), CornerRadii{}))
			probe(l)
		}, []int{1, 1, 1}},
		{"transparent group drops", func(root *DisplayList) {
			probe(root.Layer(LayerOptions{Transparency: 1}))
			probe(root.Layer(LayerOptions{Transparency: 7}))
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list := NewDisplayList()
			tc.draw(list)
			var depth []int
			for it := range list.Items() {
				n := 0
				for id := it.Layer(); id != NoLayer; {
					_, id, _ = list.LayerInfo(id)
					n++
				}
				depth = append(depth, n)
			}
			if !slices.Equal(depth, tc.depth) {
				t.Fatalf("layer depths = %v, want %v", depth, tc.depth)
			}
		})
	}
}

func TestLayerKeepsClipAndBounds(t *testing.T) {
	list := NewDisplayList()
	clipped := list.Clip(rect(2, 3, 10, 10), UniformRadii(3))
	layer := clipped.Layer(LayerOptions{Transparency: 0.25, Blend: BlendMultiply})
	if layer.Bounds() != clipped.Bounds() {
		t.Fatalf("layer bounds = %+v, parent = %+v", layer.Bounds(), clipped.Bounds())
	}
	probe(layer)
	var layerID LayerID
	var clipID ClipID
	for it := range list.Items() {
		layerID, clipID = it.Layer(), it.Clip()
	}
	opts, parent, clip := list.LayerInfo(layerID)
	if opts != (LayerOptions{Transparency: 0.25, Blend: BlendMultiply}) {
		t.Fatalf("layer options = %+v", opts)
	}
	if parent != NoLayer || clip != clipID || clip == NoClip {
		t.Fatalf("layer parent = %v, clip = %v, item clip = %v", parent, clip, clipID)
	}
}

func TestLayerOptionsAreSanitized(t *testing.T) {
	nan := float32(math.NaN())
	for _, tc := range []struct {
		name string
		in   LayerOptions
		want LayerOptions
	}{
		{"zero", LayerOptions{}, LayerOptions{}},
		{"negative", LayerOptions{Transparency: -1}, LayerOptions{}},
		{"nan", LayerOptions{Transparency: nan}, LayerOptions{}},
		{"mid", LayerOptions{Transparency: 0.4}, LayerOptions{Transparency: 0.4}},
		{"unknown blend", LayerOptions{Blend: 200}, LayerOptions{Blend: BlendNormal}},
		{"last blend", LayerOptions{Blend: BlendExclusion}, LayerOptions{Blend: BlendExclusion}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list := NewDisplayList()
			probe(list.Layer(tc.in))
			for it := range list.Items() {
				if got, _, _ := list.LayerInfo(it.Layer()); got != tc.want {
					t.Fatalf("options = %+v, want %+v", got, tc.want)
				}
			}
			if list.Len() != 1 {
				t.Fatalf("recorded %d items", list.Len())
			}
		})
	}
	list := NewDisplayList()
	if opts, parent, clip := list.LayerInfo(NoLayer); opts != (LayerOptions{}) || parent != NoLayer || clip != NoClip {
		t.Fatal("NoLayer has options")
	}
	if opts, _, _ := list.LayerInfo(LayerID(5)); opts != (LayerOptions{}) {
		t.Fatal("unknown layer has options")
	}
}

func TestImageTransparencyIsClamped(t *testing.T) {
	nan := float32(math.NaN())
	for _, tc := range []struct{ in, want float32 }{
		{0, 0}, {0.3, 0.3}, {-2, 0}, {5, 1}, {nan, 0},
	} {
		list := NewDisplayList()
		list.DrawImage(Image{Bounds: rect(0, 0, 1, 1), Transparency: tc.in})
		for it := range list.Items() {
			if got := it.Image().Transparency; got != tc.want {
				t.Fatalf("Transparency(%v) = %v, want %v", tc.in, got, tc.want)
			}
		}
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

func TestRoundedClipsStopsEarly(t *testing.T) {
	list := NewDisplayList()
	sub := list.Clip(rect(0, 0, 100, 100), UniformRadii(10)).
		Clip(rect(10, 10, 50, 50), UniformRadii(5))
	probe(sub)
	var id ClipID
	for it := range list.Items() {
		id = it.Clip()
	}
	n := 0
	for range list.RoundedClips(id) {
		n++
		break
	}
	if n != 1 {
		t.Fatalf("visited %d clips after break", n)
	}
}

func TestResetReusesFrameStorage(t *testing.T) {
	list := NewDisplayList()
	list.SetViewport(geom.Size{Width: 800, Height: 600}, -1)
	drawFrame(list)
	drawLayers(list)
	list.Reset()
	if list.Len() != 0 || list.HasEffects() {
		t.Fatal("reset retained frame data")
	}
	if size, scale := list.Viewport(); scale != 1 || size.Width != 800 {
		t.Fatal("reset changed viewport settings")
	}
	allocs := testing.AllocsPerRun(10, func() {
		list.Reset()
		drawFrame(list)
		drawLayers(list)
	})
	if allocs != 0 {
		t.Fatalf("warmed frame allocated %v times", allocs)
	}
}

func TestBackdropAndLayerItems(t *testing.T) {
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
	layer := s.Layer(LayerOptions{Blend: BlendMultiply})
	layer.DrawRect(Rect{Bounds: rect(5, 6, 10, 10)})

	if !s.HasEffects() {
		t.Fatal("list with effects must report HasEffects")
	}
	want := []ItemKind{ItemBackdropFilter, ItemRect}
	if got := kinds(s); !slices.Equal(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	for it := range s.Items() {
		if it.Kind() == ItemBackdropFilter && it.BackdropFilter().Matrix != mat {
			t.Fatalf("filter = %+v", it.BackdropFilter())
		}
	}

	s.Reset()
	if s.HasEffects() || s.Len() != 0 {
		t.Fatal("Reset retained backdrop filters or layers")
	}
}

func drawFrame(list *DisplayList) {
	foreground := RGBA8(255, 255, 255, 255)
	for row := range 100 {
		bounds := rect(0, float32(row*24), 320, 24)
		clip := list.Clip(bounds, UniformRadii(2))
		clip.DrawShadow(Shadow{
			Bounds:     bounds,
			BlurRadius: 2,
			Color:      RGBA8(0, 0, 0, 64),
		})
		clip.DrawRect(Rect{Bounds: bounds, Background: RGBA8(16, 32, 64, 255)})
		clip.DrawImage(Image{
			Bounds: rect(2, bounds.Origin.Y, 16, 16),
			Tint:   foreground,
		})
		for i := range label {
			label[i] = Glyph{
				Bounds: rect(float32(24+i*8), bounds.Origin.Y, 8, 16),
				Region: TextureRegion{X: uint16(i * 8), Width: 8, Height: 16},
				Color:  foreground,
			}
		}
		clip.DrawGlyphs(label[:]...)
	}
}

var label [7]Glyph

func drawLayers(list *DisplayList) {
	for row := range 20 {
		bounds := rect(0, float32(row*24), 320, 24)
		layer := list.Clip(bounds, CornerRadii{}).Layer(LayerOptions{Transparency: 0.5})
		layer.DrawRect(Rect{Bounds: bounds})
		layer.DrawImage(Image{Bounds: bounds})
	}
}

func TestDisplayListTextureDefinitions(t *testing.T) {
	l := NewDisplayList()
	glyph, image := GlyphTextureID(17, 0, 0), ImageTextureID(17)
	cases := []struct {
		id   TextureID
		data TextureData
	}{
		{glyph, TextureData{FormatR8, 2, 1, []byte{1, 2}}},
		{image, TextureData{FormatRGBA8, 1, 1, []byte{3, 4, 5, 6}}},
	}
	for _, tc := range cases {
		data := tc.data
		data.Pixels = slices.Clone(data.Pixels)
		l.Clip(geom.Rect{}, CornerRadii{}).DefineTexture(tc.id, data)
		clear(data.Pixels)
	}
	n := 0
	for id, data := range l.Defines() {
		if n >= len(cases) {
			t.Fatal("unexpected extra definition")
		}
		want := cases[n]
		if id != want.id || data.Width != want.data.Width || data.Height != want.data.Height ||
			data.Format != want.data.Format || !slices.Equal(data.Pixels, want.data.Pixels) {
			t.Errorf("definition %d = %v %v, want %v", n, id, data, want)
		}
		n++
	}
	if n != len(cases) || glyph == image {
		t.Fatalf("got %d definitions, distinct IDs = %v", n, glyph != image)
	}
	l.Reset()
	for range l.Defines() {
		t.Fatal("definition survived reset")
	}
	if allocs := testing.AllocsPerRun(10, func() {
		l.Reset()
		for _, tc := range cases {
			l.DefineTexture(tc.id, tc.data)
		}
	}); allocs != 0 {
		t.Errorf("pooled definitions allocated %v times", allocs)
	}
}

func BenchmarkDisplayListTextDefinitions(b *testing.B) {
	list := NewDisplayList()
	glyphs := make([]Glyph, 96)
	bitmap := TextureData{Format: FormatR8, Width: 8, Height: 16, Pixels: make([]byte, 128)}
	for i := range glyphs {
		glyphs[i] = Glyph{Bounds: rect(float32(i*8), 0, 8, 16)}
	}
	record := func() {
		list.Reset()
		for i := range glyphs {
			list.DefineTexture(GlyphTextureID(1, uint32(i), 0), bitmap)
		}
		for range 80 {
			list.DrawGlyphs(glyphs...)
		}
	}
	record()
	b.ReportAllocs()
	for b.Loop() {
		record()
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

func BenchmarkDisplayListLayers(b *testing.B) {
	list := NewDisplayList()
	drawLayers(list)
	b.ReportAllocs()
	for b.Loop() {
		list.Reset()
		drawLayers(list)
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
