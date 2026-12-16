package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

func TestDocumentLayoutPipeline(t *testing.T) {
	for _, tc := range []struct {
		name    string
		surface int
		version uint64
	}{
		{"deferred", 0, 1},
		{"committed", 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, root, _ := newBenchPipeline(1, 1)
			v := p.DocumentLayout()
			if v != p.DocumentLayout() || v.LayoutVersion() != 1 {
				t.Fatal("expected one persistent layout provider after initial commit")
			}
			probe := &frameProbe{surface: tc.surface}
			p.Target, p.Painter = probe, probe
			n := p.Document.CreateElement("added", nil)
			root.AppendChild(n)
			frag := v.GetFragment(n)
			ro := p.RenderObject(n)
			if frag == nil || ro == nil || frag != ro.Fragment() || !v.IsRendered(n) {
				t.Fatal("fragment query did not synchronize the new child")
			}
			if v.GetLayoutStyle(n) != ro.LayoutStyle() || v.LayoutVersion() != 1 {
				t.Error("forced layout must use the pipeline style without committing")
			}
			if probe.paints != 0 || probe.commits != 0 {
				t.Error("synchronous query reached the frame target")
			}
			root.RemoveChild(n)
			v.EnsureFreshLayout()
			if v.IsRendered(n) || v.GetFragment(n) != nil || v.GetLayoutStyle(n) != nil {
				t.Error("detached node still mapped")
			}
			if err := p.Render(nil); err != nil {
				t.Fatal(err)
			}
			if got := v.LayoutVersion(); got != tc.version || got != p.LayoutVersion() {
				t.Errorf("version = %d, want %d", got, tc.version)
			}
		})
	}
}

type textGrid struct{ scale layout.Unit }

var _ layout.TextHitTester = textGrid{}

func (g textGrid) PositionForOffset(
	_ *layout.Fragment, offset int,
) (layout.Unit, layout.Unit, bool) {
	return layout.Unit(offset%4) * g.scale, layout.Unit(offset/4) * g.scale, true
}

func (g textGrid) OffsetAtPoint(_ *layout.Fragment, pt layout.Point) int {
	return int(pt.Y/g.scale)*4 + int(pt.X/g.scale)
}

func TestDocumentLayoutText(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scale  layout.Unit
		origin layout.Point
	}{
		{"inline", 1, layout.Pt(2, 3)},
		{"pixels", 64, layout.Point{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := internaldom.NewDocument()
			tree := render.NewRenderView()
			s := tc.scale
			tree.SetViewportSize(geom.Size{Width: float32(10 * s), Height: float32(8 * s)})
			p := testLayoutPipeline(doc, tree)
			p.QuantumScale = float32(s)
			p.TextHitTester = textGrid{s}
			if tc.origin != (layout.Point{}) {
				p.RootOffset = func() layout.Point { return tc.origin }
			}
			n := doc.CreateTextNode("abcdefgh", nil)
			ro := render.NewText(n, nil)
			p.SetRenderObject(n, ro)
			frag := &layout.Fragment{Node: ro, Size: layout.Size{Width: 4 * s, Height: 2 * s}}
			for i := range 2 {
				line := &layout.Fragment{
					Node: ro, Size: layout.Size{Width: 4 * s, Height: s},
					Text: []layout.ShapedCluster{{Bytes: []byte("abcd"), Advance: 4 * s}},
				}
				frag.Children = append(frag.Children, layout.FragmentLink{
					Offset: layout.Pt(0, layout.Unit(i)*s), Fragment: line,
				})
			}
			ro.SetCachedLayout(layout.ConstraintSpace{}, frag)
			tree.SetCachedLayout(layout.ConstraintSpace{}, frag)
			v := p.DocumentLayout()
			if got := v.ViewportSize(); got != (geom.Size{Width: 10, Height: 8}) {
				t.Errorf("viewport = %v", got)
			}
			pos, ok := v.GetCaretPosition(n, 5)
			if !ok || pos != (geom.Point{X: 1, Y: 1}) || v.ByteOffsetAtPoint(n, 1, 1) != 5 {
				t.Errorf("caret = %v, %v; expected round trip at (1,1)", pos, ok)
			}
			up := v.MoveCursorVertically(n, 5, -1, pos)
			if up != 1 || v.MoveCursorVertically(n, 5, 1, pos) != 5 {
				t.Error("vertical movement lost column or crossed last line")
			}
			bounds, _, ok := v.GetScrolledAbsoluteBounds(n)
			if !ok || bounds.Origin != v.logicalRect(layout.Rect{Origin: tc.origin}).Origin {
				t.Errorf("bounds = %v, %v", bounds, ok)
			}
			got, offset := v.NodeAtPoint(bounds.Origin.X+1, bounds.Origin.Y+1)
			if got != n || offset != 5 {
				t.Errorf("text hit = %v, %d; want second line offset 5", got, offset)
			}
		})
	}
}

func TestDocumentLayoutScrollbar(t *testing.T) {
	for _, tc := range []struct {
		name string
		x    float32
		want bool
	}{
		{"content", 2, false},
		{"thumb", 9, true},
		{"outside", 10, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := internaldom.NewDocument()
			tree := render.NewRenderView()
			p := testLayoutPipeline(doc, tree)
			n := doc.CreateElement("scroll", nil)
			box := render.NewBox(n, n)
			box.SetLayoutStyle(layout.Style{OverflowY: layout.OverflowScroll})
			p.SetRenderObject(n, box)
			child := &layout.Fragment{Size: layout.Size{Width: 9, Height: 20}}
			frag := &layout.Fragment{
				Node: box, Size: layout.Size{Width: 10, Height: 8},
				HasScrollbarY: true, Metrics: layout.LayoutMetrics{ScrollbarWidth: 1},
				Children: []layout.FragmentLink{{Fragment: child}},
			}
			tree.SetCachedLayout(layout.ConstraintSpace{}, frag)
			box.SetCachedLayout(layout.ConstraintSpace{}, frag)
			p.ScrollOffset = func(
				render.Object, dom.Element, *layout.Fragment,
			) (float32, float32, float32, float32) {
				return 0, 3, 0, 12
			}
			p.ScrollbarHitTest = func(q ScrollbarQuery) (ScrollbarHit, bool) {
				wrongNode := q.Object != box || q.Element != n || q.Fragment != frag
				if wrongNode || q.Offset.Y != 3 || q.Max.Y != 12 {
					t.Errorf("incorrect scrollbar query: %+v", q)
				}
				return ScrollbarHit{Element: n, Part: ScrollbarPartThumb}, q.Point.X == 9
			}
			v := p.DocumentLayout()
			if size, ok := v.GetSize(n); !ok || size != (geom.Size{Width: 10, Height: 8}) {
				t.Errorf("size = %v, %v", size, ok)
			}
			if x, y := v.GetMaxScroll(n); x != 0 || y != 12 || v.ScrollbarSize(n).Width != 1 {
				t.Errorf("scroll limits = %v, %v, bars = %v", x, y, v.ScrollbarSize(n))
			}
			hit, ok := v.HitTestScrollbar(tc.x, 2)
			if ok != tc.want || (ok && (hit.Element != n || hit.Part != ScrollbarPartThumb)) {
				t.Errorf("scrollbar hit = %+v, %v", hit, ok)
			}
		})
	}
}

func TestDocumentLayoutLogicalGeometry(t *testing.T) {
	for _, port := range []struct {
		name  string
		scale layout.Unit
		left  float32
	}{
		{"terminal cells", 1, 3},
		{"fractional GUI pixels", 64, 3.25},
	} {
		t.Run(port.name, func(t *testing.T) {
			const width, height = 12, 8
			doc := internaldom.NewDocument()
			tree := render.NewRenderView()
			p := testLayoutPipeline(doc, tree)
			p.QuantumScale = float32(port.scale)
			p.SetRenderObject(doc, nil)
			addOverlay := func(name string) dom.Element {
				node := doc.CreateElement(name, nil)
				box := render.NewBox(node, node)
				box.SetOffset(layout.Pt(layout.Unit(port.left*float32(port.scale)), 0))
				box.SetLayoutStyle(layout.Style{
					Display:     layout.DisplayBlock,
					BorderWidth: layout.Edges{Left: port.scale, Bottom: port.scale},
					Padding:     layout.Edges{Top: port.scale, Right: port.scale},
				})
				box.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{
					Node: box,
					Size: layout.Size{Width: width * port.scale, Height: height * port.scale},
					Metrics: layout.LayoutMetrics{
						ScrollbarWidth: port.scale, ScrollbarHeight: port.scale,
					},
					HasScrollbarX: true, HasScrollbarY: true,
				})
				p.SetRenderObject(node, box)
				tree.SetOverlays(append(tree.Overlays(), box))
				return node
			}
			addOverlay("back")
			front := addOverlay("front")
			clearFixtureLayout(tree)
			dl := p.DocumentLayout()
			wantBorder := geom.Rect{
				Origin: geom.Point{X: port.left}, Size: geom.Size{Width: width, Height: height},
			}
			if got, ok := dl.GetBoundingClientRect(front); !ok || got != wantBorder {
				t.Errorf("border box = %v, %v; want %v", got, ok, wantBorder)
			}
			wantContent := geom.Rect{
				Origin: geom.Point{X: port.left + 1, Y: 1},
				Size:   geom.Size{Width: width - 3, Height: height - 3},
			}
			if got, ok := dl.GetContentRect(front); !ok || got != wantContent {
				t.Errorf("content box = %v, %v; want %v", got, ok, wantContent)
			}
			if got := dl.HitTest(port.left, 0); got != front {
				t.Errorf("hit at left edge = %v; want front overlay", got)
			}
			if got := dl.HitTest(port.left+width, 0); got != nil {
				t.Errorf("hit at exclusive right edge = %v; want nil", got)
			}
			if !dl.IsRendered(front) || dl.IsRendered(doc) {
				t.Error("only mapped, visible nodes should participate in rendering")
			}
			p.RenderObject(front).SetLayoutStyle(layout.Style{Display: layout.DisplayNone})
			clearFixtureLayout(tree)
			if dl.IsRendered(front) {
				t.Error("display:none participates in rendering")
			}
		})
	}
}

func TestHitTest_OverlayBeforeDocument(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	child := doc.CreateElement("child", nil)
	childBox := render.NewBox(child, child)
	dl := hitTestLayout([]layout.FragmentLink{{
		Fragment: &layout.Fragment{Node: childBox, Size: layout.Size{Width: 20, Height: 10}},
	}})

	overlay := doc.CreateElement("overlay", nil)
	overlayBox := render.NewBox(overlay, overlay)
	overlayBox.SetOffset(layout.Pt(5, 5))
	overlayBox.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{
		Node: overlayBox, Size: layout.Size{Width: 10, Height: 10},
	})
	dl.pipeline.View.SetOverlays([]render.Object{overlayBox})
	clearFixtureLayout(dl.pipeline.View)

	if got := dl.HitTest(7, 7); got != overlay {
		t.Errorf("hit where overlay and document overlap = %v, want overlay", got)
	}
	if got := dl.HitTest(2, 2); got != child {
		t.Errorf("hit outside overlay = %v, want document child", got)
	}
}

func TestHitTest_TopmostObject(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	back := doc.CreateElement("back", nil)
	front := doc.CreateElement("front", nil)
	size := layout.Size{Width: 40, Height: 10}
	dl := hitTestLayout([]layout.FragmentLink{
		{Fragment: &layout.Fragment{Node: render.NewBox(back, back), Size: size}},
		{
			Offset:   layout.Pt(5, 0),
			Fragment: &layout.Fragment{Node: render.NewBox(front, front), Size: size},
		},
	})

	if got := dl.HitTest(10, 5); got != front {
		t.Errorf("hit where siblings overlap = %v, want last sibling", got)
	}
}

func testLayoutPipeline(doc dom.Document, tree *render.RenderView) *benchPipeline {
	p := NewPipeline(doc, tree, nil, Port[benchComputed, benchComputed, int]{})
	internaldom.AsDirty(doc).ClearSyncFlags()
	clearFixtureLayout(tree)
	return p
}

func clearFixtureLayout(tree *render.RenderView) {
	const flags = render.DirtyStyle | render.DirtyLayout
	tree.ClearDirtyRecursive(flags)
	for _, overlay := range tree.Overlays() {
		overlay.ClearDirtyRecursive(flags)
	}
}

func hitTestLayout(
	children []layout.FragmentLink,
) *DocumentLayout[benchComputed, benchComputed, int] {
	tree := render.NewRenderView()
	tree.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{
		Size: layout.Size{Width: 80, Height: 24}, Children: children,
	})
	return testLayoutPipeline(internaldom.NewDocument(), tree).DocumentLayout()
}

func BenchmarkHitTest_FullScreenTree(b *testing.B) {
	const cols, rows = 80, 24
	doc := internaldom.NewDocument()
	tree := render.NewRenderView()
	root := &layout.Fragment{Size: layout.Size{Width: cols, Height: rows}}
	root.Children = make([]layout.FragmentLink, 0, cols*rows)
	for y := range rows {
		for x := range cols {
			node := doc.CreateElement("cell", nil)
			box := render.NewBox(node, node)
			root.Children = append(root.Children, layout.FragmentLink{
				Offset: layout.Pt(layout.Unit(x), layout.Unit(y)),
				Fragment: &layout.Fragment{
					Node: box,
					Size: layout.Size{Width: 1, Height: 1},
				},
			})
		}
	}
	tree.SetCachedLayout(layout.ConstraintSpace{}, root)
	dl := testLayoutPipeline(doc, tree).DocumentLayout()
	want := root.Children[0].Fragment.Node.(render.Object).EventTarget()
	if got := dl.HitTest(0, 0); got != want {
		b.Fatalf("hit at first cell = %v, want %v", got, want)
	}

	i := 0
	for b.Loop() {
		_ = dl.HitTest(float32(i%cols), float32((i/cols)%rows))
		i++
	}
}

func TestDocumentLayout_HitTargetCache(t *testing.T) {
	doc := internaldom.NewDocument()
	a := doc.CreateElement("a", nil)
	b := doc.CreateElement("b", nil)
	boxA := render.NewBox(a, a)
	boxB := render.NewBox(b, b)

	size := layout.Size{Width: 10, Height: 10}
	dl := hitTestLayout([]layout.FragmentLink{
		{Offset: layout.Pt(0, 0), Fragment: &layout.Fragment{Node: boxA, Size: size}},
		{Offset: layout.Pt(10, 0), Fragment: &layout.Fragment{Node: boxB, Size: size}},
	})

	// Cache target b at (2, 2); matching HitTest(2, 2) must return cached target without walking.
	dl.CacheHitTarget(2, 2, b)
	if got := dl.HitTest(2, 2); got != b {
		t.Fatalf("cached HitTest(2,2) = %v, want %v", got, b)
	}
	// Different coordinate bypasses cache and resolves real target a.
	if got := dl.HitTest(3, 2); got != a {
		t.Fatalf("uncached HitTest(3,2) = %v, want %v", got, a)
	}
	// After ClearHitCache, (2, 2) resolves real target a.
	dl.ClearHitCache()
	if got := dl.HitTest(2, 2); got != a {
		t.Fatalf("cleared HitTest(2,2) = %v, want %v", got, a)
	}
}
