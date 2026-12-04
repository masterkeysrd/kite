package engine

import (
	"slices"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/style"
)

var _ dom.View = (*domViewProxy)(nil)

type domViewProxy struct {
	e *Engine
}

func (p *domViewProxy) GetBoundingClientRect(n dom.Node) (geom.Rect, bool) {
	rect, ok := p.LayoutBounds(n)
	return cellRect(rect), ok
}

func (p *domViewProxy) LayoutBounds(n dom.Node) (layout.Rect, bool) {
	rect, _, ok := p.scrolledBounds(n)
	return rect, ok
}

func cellPoint(p layout.Point) geom.Point {
	return geom.Point{X: int(p.X), Y: int(p.Y)}
}

func cellSize(s layout.Size) geom.Size {
	return geom.Size{Width: int(s.Width), Height: int(s.Height)}
}

func cellRect(r layout.Rect) geom.Rect {
	return geom.Rect{Origin: cellPoint(r.Origin), Size: cellSize(r.Size)}
}

func (p *domViewProxy) GetLayoutStyle(n dom.Node) *layout.Style {
	if ro := p.e.RenderObject(n); ro != nil {
		return ro.LayoutStyle()
	}
	return nil
}

func (p *domViewProxy) GetComputedStyle(n dom.Node) *style.Computed {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return nil
	}
	return ro.ComputedStyle()
}

func (p *domViewProxy) GetSize(n dom.Node) (geom.Size, bool) {
	p.e.EnsureFreshLayout()

	ro := p.e.RenderObject(n)
	if ro == nil {
		return geom.Size{}, false
	}

	frag := ro.Fragment()
	if frag == nil {
		return geom.Size{}, false
	}

	return cellSize(frag.Size), true
}

func (p *domViewProxy) GetFragment(n dom.Node) *layout.Fragment {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return nil
	}
	return ro.Fragment()
}

func (p *domViewProxy) ScrollbarSize(n dom.Node) geom.Size {
	if frag := p.GetFragment(n); frag != nil {
		return cellSize(frag.ScrollbarSize())
	}
	return geom.Size{}
}

func (p *domViewProxy) GetMaxScroll(n dom.Node) (x, y int) {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return 0, 0
	}
	sx, sy := ro.MaxScroll()
	return int(sx), int(sy)
}

func (p *domViewProxy) GetCaretPosition(n dom.Node, offset int) (geom.Point, bool) {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return geom.Point{}, false
	}
	frag := ro.Fragment()
	if frag == nil {
		return geom.Point{}, false
	}
	x, y, ok := p.e.textHitTester.PositionForOffset(frag, offset)
	return cellPoint(layout.Pt(x, y)), ok
}

func (p *domViewProxy) MoveCursorVertically(n dom.Node, offset int, delta int, x, y int) int {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return offset
	}
	frag := ro.Fragment()
	if frag == nil {
		return offset
	}

	for i, line := range frag.Children {
		if layout.Unit(y) < line.Offset.Y || layout.Unit(y) >= line.Offset.Y+line.Fragment.Size.Height {
			continue
		}
		next := i + delta
		if next < 0 || next >= len(frag.Children) {
			return offset
		}
		return p.e.textHitTester.OffsetAtPoint(frag, layout.Pt(layout.Unit(x), frag.Children[next].Offset.Y))
	}
	return offset
}

func (p *domViewProxy) ByteOffsetAtPoint(n dom.Node, x, y int) int {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return 0
	}
	frag := ro.Fragment()
	if frag == nil {
		return 0
	}
	return p.e.textHitTester.OffsetAtPoint(frag, layout.Pt(layout.Unit(x), layout.Unit(y)))
}

func (p *domViewProxy) NodeAtPoint(x, y int) (dom.Node, int) {
	p.e.EnsureFreshLayout()

	// Check overlays first in reverse order (top-most overlay first)
	point := layout.Pt(layout.Unit(x), layout.Unit(y))
	overlays := p.e.renderView.Overlays()
	for _, overlay := range slices.Backward(overlays) {

		offset := overlay.Offset()
		frag := overlay.Fragment()
		if frag != nil {
			bounds := layout.Rect{Origin: offset, Size: frag.Size}
			if bounds.Contains(point) {
				byteOffset := p.e.textHitTester.OffsetAtPoint(frag, layout.Pt(point.X-offset.X, point.Y-offset.Y))
				ln := overlay.LogicalNode()
				if ln != nil {
					return p.e.document.FindNodeAtByteOffset(ln, byteOffset)
				}
			}
		}
	}

	root := p.e.renderView.Fragment()
	if root == nil {
		return nil, 0
	}
	offset := p.e.inlineRootOffset()
	byteOffset := p.e.textHitTester.OffsetAtPoint(root, layout.Pt(point.X-offset.X, point.Y-offset.Y))
	return p.e.document.FindNodeAtByteOffset(p.e.document, byteOffset)
}

func (p *domViewProxy) GetScrolledAbsoluteBounds(n dom.Node) (geom.Rect, geom.Rect, bool) {
	rect, clip, ok := p.scrolledBounds(n)
	return cellRect(rect), cellRect(clip), ok
}

func (p *domViewProxy) scrolledBounds(n dom.Node) (layout.Rect, layout.Rect, bool) {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return layout.Rect{}, layout.Rect{}, false
	}

	var path []layout.Node
	for curr := ro; curr != nil; curr = curr.Parent() {
		path = append(path, curr)
	}

	// Check overlays first
	for _, overlay := range p.e.renderView.Overlays() {
		if frag := overlay.Fragment(); frag != nil {
			if rect, clip, found := layout.ScrolledAbsoluteBoundsPath(frag, ro, path); found {
				rect = rect.Translate(overlay.Offset())
				clip = clip.Translate(overlay.Offset())
				return rect, clip, true
			}
		}
	}

	root := p.e.renderView.Fragment()
	if root == nil {
		return layout.Rect{}, layout.Rect{}, false
	}
	rect, clip, found := layout.ScrolledAbsoluteBoundsPath(root, ro, path)
	if found {
		offset := p.e.inlineRootOffset()
		rect = rect.Translate(offset)
		clip = clip.Translate(offset)
	}
	return rect, clip, found
}

func (p *domViewProxy) ColorScheme() style.ColorScheme { return p.e.ColorScheme() }

func (p *domViewProxy) ViewportSize() geom.Size {
	return p.e.renderView.ViewportSize()
}

func (p *domViewProxy) LayoutVersion() uint64 {
	return p.e.frameVersion
}
