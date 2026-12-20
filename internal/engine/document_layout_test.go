package engine

import (
	"reflect"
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
			n := p.Document.CreateElement("added")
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
			n := doc.CreateTextNode("abcdefgh")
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
			n := doc.CreateElement("scroll")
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
			if size, ok := v.Size(n); !ok || size != (geom.Size{Width: 10, Height: 8}) {
				t.Errorf("size = %v, %v", size, ok)
			}
			if x, y := v.MaxScroll(n); x != 0 || y != 12 || v.ScrollbarSize(n).Width != 1 {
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
				node := doc.CreateElement(name)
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
			if got, ok := dl.BoundingClientRect(front); !ok || got != wantBorder {
				t.Errorf("border box = %v, %v; want %v", got, ok, wantBorder)
			}
			wantContent := geom.Rect{
				Origin: geom.Point{X: port.left + 1, Y: 1},
				Size:   geom.Size{Width: width - 3, Height: height - 3},
			}
			if got, ok := dl.ContentRect(front); !ok || got != wantContent {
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
	child := doc.CreateElement("child")
	childBox := render.NewBox(child, child)
	dl := hitTestLayout([]layout.FragmentLink{{
		Fragment: &layout.Fragment{Node: childBox, Size: layout.Size{Width: 20, Height: 10}},
	}})

	overlay := doc.CreateElement("overlay")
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
	back := doc.CreateElement("back")
	front := doc.CreateElement("front")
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
			node := doc.CreateElement("cell")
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
	a := doc.CreateElement("a")
	b := doc.CreateElement("b")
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

// styledFragment registers a render box for el with ls and returns its fragment.
func styledFragment(
	dl *DocumentLayout[benchComputed, benchComputed, int],
	el dom.Element,
	ls layout.Style,
	size layout.Size,
	children ...layout.FragmentLink,
) (*render.Box, *layout.Fragment) {
	box := render.NewBox(el, el)
	box.SetLayoutStyle(ls)
	dl.pipeline.SetRenderObject(el, box)

	return box, &layout.Fragment{Node: box, Size: size, Children: children}
}

func TestHitTest_VisibilityAndPointerEvents(t *testing.T) {
	t.Parallel()

	hidden := layout.Style{Visibility: layout.VisibilityHidden}
	passive := layout.Style{PointerEvents: layout.PointerEventsNone}
	revealed := layout.Style{Visibility: layout.VisibilityVisible}
	active := layout.Style{PointerEvents: layout.PointerEventsAuto}

	tests := []struct {
		name   string
		parent layout.Style
		child  layout.Style
	}{
		{"visibility hidden with visible child", hidden, revealed},
		{"pointer-events none with auto child", passive, active},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			doc := internaldom.NewDocument()
			under, parent, child := doc.CreateElement("under"), doc.CreateElement("parent"),
				doc.CreateElement("child")
			dl := hitTestLayout(nil)
			size := layout.Size{Width: 40, Height: 20}

			_, underFrag := styledFragment(dl, under, layout.Style{}, size)
			_, childFrag := styledFragment(dl, child, tc.child, layout.Size{Width: 10, Height: 10})
			_, parentFrag := styledFragment(dl, parent, tc.parent, size, layout.FragmentLink{
				Offset:   layout.Pt(10, 5),
				Fragment: childFrag,
			})
			root := dl.pipeline.View.Fragment()
			root.Children = []layout.FragmentLink{
				{Fragment: underFrag},
				{Fragment: parentFrag},
			}
			clearFixtureLayout(dl.pipeline.View)

			if got := dl.HitTest(12, 7); got != child {
				t.Errorf("hit on the overriding child = %v, want child", got)
			}
			if got := dl.HitTest(2, 2); got != under {
				t.Errorf("hit on the skipped parent = %v, want the box underneath", got)
			}
		})
	}
}

func TestHitTest_SkippedLeafFallsThrough(t *testing.T) {
	t.Parallel()

	for name, ls := range map[string]layout.Style{
		"hidden":         {Visibility: layout.VisibilityHidden},
		"pointer events": {PointerEvents: layout.PointerEventsNone},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			doc := internaldom.NewDocument()
			back, front, container := doc.CreateElement("back"), doc.CreateElement("front"),
				doc.CreateElement("container")
			dl := hitTestLayout(nil)
			size := layout.Size{Width: 10, Height: 10}

			_, backFrag := styledFragment(dl, back, layout.Style{}, size)
			_, frontFrag := styledFragment(dl, front, ls, size)
			_, containerFrag := styledFragment(dl, container, layout.Style{}, size,
				layout.FragmentLink{Fragment: backFrag},
				layout.FragmentLink{Fragment: frontFrag},
			)
			dl.pipeline.View.Fragment().Children = []layout.FragmentLink{{Fragment: containerFrag}}
			clearFixtureLayout(dl.pipeline.View)

			if got := dl.HitTest(3, 3); got != back {
				t.Errorf("hit = %v, want the sibling beneath the skipped leaf", got)
			}
		})
	}
}

func TestHitTest_SkippedOverlayFallsThroughToDocument(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	page, overlay, button := doc.CreateElement("page"), doc.CreateElement("overlay"),
		doc.CreateElement("button")
	dl := hitTestLayout(nil)

	_, pageFrag := styledFragment(dl, page, layout.Style{}, layout.Size{Width: 40, Height: 20})
	dl.pipeline.View.Fragment().Children = []layout.FragmentLink{{Fragment: pageFrag}}

	_, buttonFrag := styledFragment(dl, button, layout.Style{}, layout.Size{Width: 5, Height: 5})
	overlayBox, overlayFrag := styledFragment(
		dl,
		overlay,
		layout.Style{PointerEvents: layout.PointerEventsNone},
		layout.Size{Width: 30, Height: 15},
		layout.FragmentLink{Offset: layout.Pt(20, 0), Fragment: buttonFrag},
	)
	overlayBox.SetCachedLayout(layout.ConstraintSpace{}, overlayFrag)
	dl.pipeline.View.SetOverlays([]render.Object{overlayBox})
	clearFixtureLayout(dl.pipeline.View)

	if got := dl.HitTest(5, 5); got != page {
		t.Errorf("click through the overlay = %v, want the page", got)
	}
	if got := dl.HitTest(22, 2); got != button {
		t.Errorf("click on the overlay's auto child = %v, want the button", got)
	}
}

func TestHitTest_HiddenWithoutVisibleDescendantMisses(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	solo := doc.CreateElement("solo")
	dl := hitTestLayout(nil)

	_, frag := styledFragment(
		dl,
		solo,
		layout.Style{Visibility: layout.VisibilityHidden},
		layout.Size{Width: 10, Height: 10},
	)
	dl.pipeline.View.Fragment().Children = []layout.FragmentLink{{Fragment: frag}}
	clearFixtureLayout(dl.pipeline.View)

	if got := dl.HitTest(3, 3); got != nil {
		t.Errorf("hit on a lone hidden box = %v, want nil", got)
	}
}

func TestDocumentLayoutIsRenderedVisibility(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	parent, shown, hiddenChild, gone := doc.CreateElement("parent"), doc.CreateElement("shown"),
		doc.CreateElement("hidden"), doc.CreateElement("gone")
	parent.AppendChild(shown)
	parent.AppendChild(hiddenChild)
	parent.AppendChild(gone)
	tree := render.NewRenderView()
	dl := testLayoutPipeline(doc, tree).DocumentLayout()

	parentBox := render.NewBox(parent, parent)
	parentBox.SetLayoutStyle(layout.Style{
		Visibility:    layout.VisibilityHidden,
		PointerEvents: layout.PointerEventsNone,
	})
	register := func(el dom.Element, ls layout.Style) {
		box := render.NewBox(el, el)
		box.SetLayoutStyle(ls)
		parentBox.InsertChild(box, nil)
		dl.pipeline.SetRenderObject(el, box)
	}
	dl.pipeline.SetRenderObject(parent, parentBox)
	register(shown, layout.Style{Visibility: layout.VisibilityVisible})
	register(hiddenChild, layout.Style{Visibility: layout.VisibilityHidden})
	register(gone, layout.Style{Visibility: layout.VisibilityVisible, Display: layout.DisplayNone})
	clearFixtureLayout(tree)

	tests := []struct {
		name string
		node dom.Node
		want bool
	}{
		{"hidden parent", parent, false},
		{"visible child of hidden parent", shown, true},
		{"hidden child", hiddenChild, false},
		{"display none child", gone, false},
	}
	for _, tc := range tests {
		if got := dl.IsRendered(tc.node); got != tc.want {
			t.Errorf("%s: IsRendered = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDocumentLayoutUserSelect(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	outer, inner, deep, loose := doc.CreateElement("outer"), doc.CreateElement("inner"),
		doc.CreateElement("deep"), doc.CreateElement("loose")
	label := doc.CreateTextNode("label")
	deep.AppendChild(label)
	inner.AppendChild(deep)
	outer.AppendChild(inner)
	tree := render.NewRenderView()
	dl := testLayoutPipeline(doc, tree).DocumentLayout()

	for el, value := range map[dom.Element]layout.UserSelect{
		outer: layout.UserSelectNone,
		inner: layout.UserSelectText,
		deep:  layout.UserSelectAuto,
		loose: layout.UserSelectAuto,
	} {
		box := render.NewBox(el, el)
		box.SetLayoutStyle(layout.Style{UserSelect: value})
		dl.pipeline.SetRenderObject(el, box)
	}
	textBox := render.NewText(label, label)
	dl.pipeline.SetRenderObject(label, textBox)
	clearFixtureLayout(tree)

	tests := []struct {
		name string
		node dom.Node
		want layout.UserSelect
	}{
		{"own value", outer, layout.UserSelectNone},
		{"descendant override", inner, layout.UserSelectText},
		{"auto inherits the nearest declared ancestor", deep, layout.UserSelectText},
		{"text node uses its parent", label, layout.UserSelectText},
		{"no declared ancestor", loose, layout.UserSelectAuto},
		{"nil node", nil, layout.UserSelectAuto},
	}
	for _, tc := range tests {
		if got := dl.EffectiveUserSelect(tc.node); got != tc.want {
			t.Errorf("%s: EffectiveUserSelect = %v, want %v", tc.name, got, tc.want)
		}
	}

	if dl.IsUserSelectable(outer) {
		t.Error("user-select: none must not be selectable")
	}
	if !dl.IsUserSelectable(label) {
		t.Error("text under a user-select: text descendant must stay selectable")
	}
	if dl.IsUserSelectable(nil) {
		t.Error("nil is not selectable")
	}
}

func TestDocumentLayoutUserSelectAllRoot(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	page, card, row, cell, plain := doc.CreateElement("page"), doc.CreateElement("card"),
		doc.CreateElement("row"), doc.CreateElement("cell"), doc.CreateElement("plain")
	word := doc.CreateTextNode("word")
	cell.AppendChild(word)
	row.AppendChild(cell)
	card.AppendChild(row)
	page.AppendChild(card)
	page.AppendChild(plain)
	tree := render.NewRenderView()
	dl := testLayoutPipeline(doc, tree).DocumentLayout()

	for el, value := range map[dom.Element]layout.UserSelect{
		page:  layout.UserSelectNone,
		card:  layout.UserSelectAll,
		row:   layout.UserSelectAuto,
		cell:  layout.UserSelectAll,
		plain: layout.UserSelectAuto,
	} {
		box := render.NewBox(el, el)
		box.SetLayoutStyle(layout.Style{UserSelect: value})
		dl.pipeline.SetRenderObject(el, box)
	}
	clearFixtureLayout(tree)

	if got := dl.UserSelectAllRoot(cell); got != card {
		t.Errorf("root from the inner all = %v, want the outermost contiguous all", got)
	}
	if got := dl.UserSelectAllRoot(word); got != card {
		t.Errorf("root from a text node = %v, want card", got)
	}
	if got := dl.UserSelectAllRoot(plain); got != nil {
		t.Errorf("root outside user-select: all = %v, want nil", got)
	}
	if got := dl.UserSelectAllRoot(nil); got != nil {
		t.Errorf("root of nil = %v, want nil", got)
	}
}

func BenchmarkHitTest_InteractionTree(b *testing.B) {
	const cols, rows = 80, 24
	doc := internaldom.NewDocument()
	dl := hitTestLayout(nil)
	hiddenLayer := doc.CreateElement("layer")
	layer := &layout.Fragment{Size: layout.Size{Width: cols, Height: rows}}
	layer.Children = make([]layout.FragmentLink, 0, cols*rows)
	for y := range rows {
		for x := range cols {
			cell := doc.CreateElement("cell")
			ls := layout.Style{}
			if (x+y)%2 == 0 {
				ls.PointerEvents = layout.PointerEventsNone
			}
			_, frag := styledFragment(dl, cell, ls, layout.Size{Width: 1, Height: 1})
			layer.Children = append(layer.Children, layout.FragmentLink{
				Offset:   layout.Pt(layout.Unit(x), layout.Unit(y)),
				Fragment: frag,
			})
		}
	}
	box := render.NewBox(hiddenLayer, hiddenLayer)
	box.SetLayoutStyle(layout.Style{Visibility: layout.VisibilityHidden})
	layer.Node = box
	dl.pipeline.View.Fragment().Children = []layout.FragmentLink{{Fragment: layer}}
	clearFixtureLayout(dl.pipeline.View)

	b.ReportAllocs()

	i := 0
	for b.Loop() {
		_ = dl.HitTest(float32(i%cols), float32((i/cols)%rows))
		i++
	}
}

func TestDocumentLayoutPublicLayoutSealsInternals(t *testing.T) {
	t.Parallel()

	p, _, _ := newBenchPipeline(1, 1)
	dl := p.DocumentLayout()
	pub := dl.PublicLayout()
	if pub == nil {
		t.Fatal("PublicLayout returned nil")
	}
	if pub != dl.PublicLayout() {
		t.Error("PublicLayout must return equal values across calls")
	}
	if _, ok := pub.(internaldom.CaretLayout); ok {
		t.Error("PublicLayout must not satisfy internaldom.CaretLayout")
	}
	wantMethods := reflect.TypeFor[dom.Layout]().NumMethod()
	if got := reflect.TypeOf(pub).NumMethod(); got != wantMethods {
		t.Errorf("PublicLayout exposes %d methods, want only the %d dom.Layout methods",
			got, wantMethods)
	}
	var nilDL *DocumentLayout[struct{}, struct{}, int]
	if nilDL.PublicLayout() != nil {
		t.Error("nil DocumentLayout.PublicLayout must return nil")
	}
}
