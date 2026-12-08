package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

func TestRenderViewLogicalGeometry(t *testing.T) {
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
			objects := make(map[dom.Node]render.Object)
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
					Node: box, Size: layout.Size{Width: width * port.scale, Height: height * port.scale},
					Metrics:       layout.LayoutMetrics{ScrollbarWidth: port.scale, ScrollbarHeight: port.scale},
					HasScrollbarX: true, HasScrollbarY: true,
				})
				objects[node] = box
				tree.SetOverlays(append(tree.Overlays(), box))
				return node
			}
			addOverlay("back")
			front := addOverlay("front")
			view := RenderView{
				QuantumScale: float32(port.scale), Tree: tree, Document: doc,
				EnsureFreshLayout: func() {}, RootOffset: func() layout.Point { return layout.Point{} },
				RenderObject: func(n dom.Node) render.Object { return objects[n] },
			}
			wantBorder := geom.Rect{Origin: geom.Point{X: port.left}, Size: geom.Size{Width: width, Height: height}}
			if got, ok := view.GetBoundingClientRect(front); !ok || got != wantBorder {
				t.Errorf("border box = %v, %v; want %v", got, ok, wantBorder)
			}
			wantContent := geom.Rect{Origin: geom.Point{X: port.left + 1, Y: 1}, Size: geom.Size{Width: width - 3, Height: height - 3}}
			if got, ok := view.GetContentRect(front); !ok || got != wantContent {
				t.Errorf("content box = %v, %v; want %v", got, ok, wantContent)
			}
			if got := view.HitTest(port.left, 0); got != front {
				t.Errorf("hit at left edge = %v; want front overlay", got)
			}
			if got := view.HitTest(port.left+width, 0); got != nil {
				t.Errorf("hit at exclusive right edge = %v; want nil", got)
			}
			if !view.IsRendered(front) || view.IsRendered(doc) {
				t.Error("only mapped, visible nodes should participate in rendering")
			}
			objects[front].SetLayoutStyle(layout.Style{Display: layout.DisplayNone})
			if view.IsRendered(front) {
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
	view := hitTestView(layout.FragmentLink{
		Fragment: &layout.Fragment{Node: childBox, Size: layout.Size{Width: 20, Height: 10}},
	})

	overlay := doc.CreateElement("overlay", nil)
	overlayBox := render.NewBox(overlay, overlay)
	overlayBox.SetOffset(layout.Pt(5, 5))
	overlayBox.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{
		Node: overlayBox, Size: layout.Size{Width: 10, Height: 10},
	})
	view.Tree.SetOverlays([]render.Object{overlayBox})

	if got := view.HitTest(7, 7); got != overlay {
		t.Errorf("hit where overlay and document overlap = %v, want overlay", got)
	}
	if got := view.HitTest(2, 2); got != child {
		t.Errorf("hit outside overlay = %v, want document child", got)
	}
}

func TestHitTest_TopmostObject(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	back := doc.CreateElement("back", nil)
	front := doc.CreateElement("front", nil)
	size := layout.Size{Width: 40, Height: 10}
	view := hitTestView(
		layout.FragmentLink{Fragment: &layout.Fragment{Node: render.NewBox(back, back), Size: size}},
		layout.FragmentLink{
			Offset:   layout.Pt(5, 0),
			Fragment: &layout.Fragment{Node: render.NewBox(front, front), Size: size},
		},
	)

	if got := view.HitTest(10, 5); got != front {
		t.Errorf("hit where siblings overlap = %v, want last sibling", got)
	}
}

func hitTestView(children ...layout.FragmentLink) RenderView {
	tree := render.NewRenderView()
	tree.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{
		Size: layout.Size{Width: 80, Height: 24}, Children: children,
	})
	return RenderView{
		QuantumScale:      1,
		Tree:              tree,
		EnsureFreshLayout: func() {},
		RootOffset:        func() layout.Point { return layout.Point{} },
	}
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
	view := RenderView{
		QuantumScale:      1,
		Tree:              tree,
		EnsureFreshLayout: func() {},
		RootOffset:        func() layout.Point { return layout.Point{} },
	}
	want := root.Children[0].Fragment.Node.(render.Object).EventTarget()
	if got := view.HitTest(0, 0); got != want {
		b.Fatalf("hit at first cell = %v, want %v", got, want)
	}

	i := 0
	for b.Loop() {
		_ = view.HitTest(float32(i%cols), float32((i/cols)%rows))
		i++
	}
}

func TestRenderView_HitTargetCache(t *testing.T) {
	doc := internaldom.NewDocument()
	a := doc.CreateElement("a", nil)
	b := doc.CreateElement("b", nil)
	boxA := render.NewBox(a, a)
	boxB := render.NewBox(b, b)

	view := hitTestView(
		layout.FragmentLink{Offset: layout.Pt(0, 0), Fragment: &layout.Fragment{Node: boxA, Size: layout.Size{Width: 10, Height: 10}}},
		layout.FragmentLink{Offset: layout.Pt(10, 0), Fragment: &layout.Fragment{Node: boxB, Size: layout.Size{Width: 10, Height: 10}}},
	)

	// Cache target b at (2, 2); matching HitTest(2, 2) must return cached target without walking.
	view.CacheHitTarget(2, 2, b)
	if got := view.HitTest(2, 2); got != b {
		t.Fatalf("cached HitTest(2,2) = %v, want %v", got, b)
	}
	// Different coordinate bypasses cache and resolves real target a.
	if got := view.HitTest(3, 2); got != a {
		t.Fatalf("uncached HitTest(3,2) = %v, want %v", got, a)
	}
	// After ClearHitCache, (2, 2) resolves real target a.
	view.ClearHitCache()
	if got := view.HitTest(2, 2); got != a {
		t.Fatalf("cleared HitTest(2,2) = %v, want %v", got, a)
	}
}
