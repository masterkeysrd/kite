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
