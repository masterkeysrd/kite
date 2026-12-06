package engine

import (
	"math"
	"slices"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/text"
)

type LayoutView interface {
	text.CaretView
	IsRendered(dom.Node) bool
	NodeAtPoint(x, y float32) (dom.Node, int)
}

var _ LayoutView = (*RenderView)(nil)

// RenderView projects a layout tree into logical coordinates for DOM queries and input.
type RenderView struct {
	// QuantumScale is the positive number of layout quanta per logical unit.
	QuantumScale      float32
	Tree              *render.RenderView
	Document          dom.Document
	RenderObject      func(dom.Node) render.Object
	EnsureFreshLayout func()
	TextHitTester     layout.TextHitTester
	RootOffset        func() layout.Point
	Version           func() uint64
}

func (view *RenderView) GetBoundingClientRect(n dom.Node) (geom.Rect, bool) {
	rect, ok := view.LayoutBounds(n)
	return view.logicalRect(rect), ok
}

func (view *RenderView) LayoutBounds(n dom.Node) (layout.Rect, bool) {
	rect, _, ok := view.ScrolledBounds(n)
	return rect, ok
}

func (view *RenderView) GetLayoutStyle(n dom.Node) *layout.Style {
	if ro := view.RenderObject(n); ro != nil {
		return ro.LayoutStyle()
	}
	return nil
}

func (view *RenderView) GetSize(n dom.Node) (geom.Size, bool) {
	view.EnsureFreshLayout()

	ro := view.RenderObject(n)
	if ro == nil {
		return geom.Size{}, false
	}

	frag := ro.Fragment()
	if frag == nil {
		return geom.Size{}, false
	}

	return view.logicalSize(frag.Size), true
}

func (view *RenderView) GetFragment(n dom.Node) *layout.Fragment {
	view.EnsureFreshLayout()
	ro := view.RenderObject(n)
	if ro == nil {
		return nil
	}
	return ro.Fragment()
}

func (view *RenderView) ScrollbarSize(n dom.Node) geom.Size {
	if frag := view.GetFragment(n); frag != nil {
		return view.logicalSize(frag.ScrollbarSize())
	}
	return geom.Size{}
}

func (view *RenderView) GetMaxScroll(n dom.Node) (x, y float32) {
	view.EnsureFreshLayout()
	ro := view.RenderObject(n)
	if ro == nil {
		return 0, 0
	}
	sx, sy := ro.MaxScroll()
	return view.logical(sx), view.logical(sy)
}

func (view *RenderView) GetCaretPosition(n dom.Node, offset int) (geom.Point, bool) {
	view.EnsureFreshLayout()
	ro := view.RenderObject(n)
	if ro == nil {
		return geom.Point{}, false
	}
	frag := ro.Fragment()
	if frag == nil {
		return geom.Point{}, false
	}
	x, y, ok := view.TextHitTester.PositionForOffset(frag, offset)
	return geom.Point{X: view.logical(x), Y: view.logical(y)}, ok
}

func (view *RenderView) MoveCursorVertically(n dom.Node, offset int, delta int, x, y float32) int {
	view.EnsureFreshLayout()
	ro := view.RenderObject(n)
	if ro == nil {
		return offset
	}
	frag := ro.Fragment()
	if frag == nil {
		return offset
	}

	for i, line := range frag.Children {
		if view.unit(y) < line.Offset.Y || view.unit(y) >= line.Offset.Y+line.Fragment.Size.Height {
			continue
		}
		next := i + delta
		if next < 0 || next >= len(frag.Children) {
			return offset
		}
		return view.TextHitTester.OffsetAtPoint(frag, layout.Pt(view.unit(x), frag.Children[next].Offset.Y))
	}
	return offset
}

func (view *RenderView) ByteOffsetAtPoint(n dom.Node, x, y float32) int {
	view.EnsureFreshLayout()
	ro := view.RenderObject(n)
	if ro == nil {
		return 0
	}
	frag := ro.Fragment()
	if frag == nil {
		return 0
	}
	return view.TextHitTester.OffsetAtPoint(frag, layout.Pt(view.unit(x), view.unit(y)))
}

func (view *RenderView) NodeAtPoint(x, y float32) (dom.Node, int) {
	view.EnsureFreshLayout()

	// Check overlays first in reverse order (top-most overlay first)
	point := layout.Pt(view.unit(x), view.unit(y))
	overlays := view.Tree.Overlays()
	for _, overlay := range slices.Backward(overlays) {
		offset := overlay.Offset()
		frag := overlay.Fragment()
		if frag != nil {
			bounds := layout.Rect{Origin: offset, Size: frag.Size}
			if bounds.Contains(point) {
				if node, runeOffset, ok := view.textPositionAtPoint(frag, offset, bounds, point); ok {
					return node, runeOffset
				}
				byteOffset := view.TextHitTester.OffsetAtPoint(frag, layout.Pt(point.X-offset.X, point.Y-offset.Y))
				if ln := overlay.LogicalNode(); ln != nil {
					return internaldom.FindNodeAtByteOffset(ln, byteOffset)
				}
			}
		}
	}

	root := view.Tree.Fragment()
	if root == nil {
		return nil, 0
	}
	offset := view.RootOffset()
	clip := layout.InfiniteRect()
	if vp := view.Tree.ViewportSize(); vp.Width > 0 && vp.Height > 0 {
		clip = layout.Rect{
			Origin: offset,
			Size:   layout.Size{Width: layout.Unit(vp.Width), Height: layout.Unit(vp.Height)},
		}
	}
	if node, runeOffset, ok := view.textPositionAtPoint(root, offset, clip, point); ok {
		return node, runeOffset
	}
	byteOffset := view.TextHitTester.OffsetAtPoint(root, layout.Pt(point.X-offset.X, point.Y-offset.Y))
	return internaldom.FindNodeAtByteOffset(view.Document, byteOffset)
}

type textPointHit struct {
	node       dom.TextNode
	frag       *layout.Fragment
	origin     layout.Point
	startRunes int
	dy, dx     int64
	found      bool
}

func (view *RenderView) textPositionAtPoint(
	root *layout.Fragment,
	origin layout.Point,
	clip layout.Rect,
	point layout.Point,
) (dom.Node, int, bool) {
	if root == nil {
		return nil, 0, false
	}
	best := textPointHit{dy: math.MaxInt64, dx: math.MaxInt64}
	view.findNearestTextFragment(root, origin, clip, point, &best)
	if !best.found {
		return nil, 0, false
	}

	startRunes, _ := countNodeRunesBefore(root, best.node, best.frag)
	localBytes := view.TextHitTester.OffsetAtPoint(best.frag, layout.Pt(point.X-best.origin.X, point.Y-best.origin.Y))
	localRunes := 0
	seenBytes := 0
	for _, c := range best.frag.Text {
		if seenBytes >= localBytes {
			break
		}
		if seenBytes+len(c.Bytes) > localBytes {
			localRunes += utf8.RuneCount(c.Bytes[:localBytes-seenBytes])
			break
		}
		seenBytes += len(c.Bytes)
		localRunes += utf8.RuneCount(c.Bytes)
	}
	return best.node, startRunes + localRunes, true
}

func (view *RenderView) findNearestTextFragment(
	frag *layout.Fragment,
	pos layout.Point,
	activeClip layout.Rect,
	point layout.Point,
	best *textPointHit,
) {
	if frag == nil {
		return
	}
	if len(frag.Text) > 0 && frag.Node != nil {
		if tn, ok := frag.Node.LogicalNode().(dom.TextNode); ok && tn != nil {
			vis := layout.Rect{Origin: pos, Size: frag.Size}.Intersect(activeClip)
			if vis.Size.Width > 0 && vis.Size.Height > 0 {
				var dy, dx int64
				switch {
				case point.Y < vis.Origin.Y:
					dy = int64(vis.Origin.Y - point.Y)
				case point.Y >= vis.Origin.Y+vis.Size.Height:
					dy = int64(point.Y - (vis.Origin.Y + vis.Size.Height) + 1)
				}
				switch {
				case point.X < vis.Origin.X:
					dx = int64(vis.Origin.X - point.X)
				case point.X >= vis.Origin.X+vis.Size.Width:
					dx = int64(point.X - (vis.Origin.X + vis.Size.Width) + 1)
				}
				if !best.found || dy < best.dy || (dy == best.dy && dx < best.dx) {
					*best = textPointHit{
						node:   tn,
						frag:   frag,
						origin: pos,
						dy:     dy,
						dx:     dx,
						found:  true,
					}
				}
			}
		}
	}

	childOrigin, newClip := frag.ChildViewportAtScale(pos, activeClip, view.QuantumScale)
	if newClip.Size.Width <= 0 || newClip.Size.Height <= 0 {
		return
	}
	for _, child := range frag.Children {
		childPos := layout.Point{
			X: childOrigin.X + child.Offset.X,
			Y: childOrigin.Y + child.Offset.Y,
		}
		view.findNearestTextFragment(child.Fragment, childPos, newClip, point, best)
	}
}

func countNodeRunesBefore(frag *layout.Fragment, target dom.TextNode, stop *layout.Fragment) (int, bool) {
	if frag == nil {
		return 0, false
	}
	if frag == stop {
		return 0, true
	}
	total := 0
	if len(frag.Text) > 0 && frag.Node != nil && frag.Node.LogicalNode() == target {
		for _, c := range frag.Text {
			total += utf8.RuneCount(c.Bytes)
		}
	}
	for _, child := range frag.Children {
		n, found := countNodeRunesBefore(child.Fragment, target, stop)
		total += n
		if found {
			return total, true
		}
	}
	return total, false
}

func (view *RenderView) GetScrolledAbsoluteBounds(n dom.Node) (geom.Rect, geom.Rect, bool) {
	rect, clip, ok := view.ScrolledBounds(n)
	return view.logicalRect(rect), view.logicalRect(clip), ok
}

func (view *RenderView) ScrolledBounds(n dom.Node) (layout.Rect, layout.Rect, bool) {
	view.EnsureFreshLayout()
	ro := view.RenderObject(n)
	if ro == nil {
		return layout.Rect{}, layout.Rect{}, false
	}

	var path []layout.Node
	for curr := ro; curr != nil; curr = curr.Parent() {
		path = append(path, curr)
	}

	// Check overlays first
	for _, overlay := range view.Tree.Overlays() {
		if frag := overlay.Fragment(); frag != nil {
			if rect, clip, found := layout.ScrolledBoundsAtScale(frag, ro, path, view.QuantumScale); found {
				rect = rect.Translate(overlay.Offset())
				clip = clip.Translate(overlay.Offset())
				return rect, clip, true
			}
		}
	}

	root := view.Tree.Fragment()
	if root == nil {
		return layout.Rect{}, layout.Rect{}, false
	}
	rect, clip, found := layout.ScrolledBoundsAtScale(root, ro, path, view.QuantumScale)
	if found {
		offset := view.RootOffset()
		rect = rect.Translate(offset)
		clip = clip.Translate(offset)
	}
	return rect, clip, found
}

func (view *RenderView) ViewportSize() geom.Size {
	size := view.Tree.ViewportSize()
	return geom.Size{Width: size.Width / view.QuantumScale, Height: size.Height / view.QuantumScale}
}

func (view *RenderView) LayoutVersion() uint64 {
	return view.Version()
}

func (view *RenderView) unit(value float32) layout.Unit {
	return layout.Unit(value * view.QuantumScale)
}
func (view *RenderView) logical(value layout.Unit) float32 { return float32(value) / view.QuantumScale }
func (view *RenderView) logicalSize(size layout.Size) geom.Size {
	return geom.Size{Width: view.logical(size.Width), Height: view.logical(size.Height)}
}
func (view *RenderView) logicalRect(rect layout.Rect) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: view.logical(rect.Origin.X), Y: view.logical(rect.Origin.Y)}, Size: view.logicalSize(rect.Size)}
}

// IsRendered reports whether the node has a visible layout style.
func (view *RenderView) IsRendered(n dom.Node) bool {
	view.EnsureFreshLayout()
	ro := view.RenderObject(n)
	return ro != nil && ro.LayoutStyle().Display != layout.DisplayNone
}

// GetContentRect excludes borders, padding, and reserved scrollbar space.
func (view *RenderView) GetContentRect(n dom.Node) (geom.Rect, bool) {
	rect, ok := view.LayoutBounds(n)
	if !ok {
		return geom.Rect{}, false
	}
	ro := view.RenderObject(n)
	style := ro.LayoutStyle()
	border, padding := style.BorderWidth, style.Padding
	var bars layout.Size
	if fragment := ro.Fragment(); fragment != nil {
		bars = fragment.ScrollbarSize()
	}
	left, top := border.Left+padding.Left, border.Top+padding.Top
	rect.Origin.X += left
	rect.Origin.Y += top
	rect.Size.Width = max(0, rect.Size.Width-left-border.Right-padding.Right-bars.Width)
	rect.Size.Height = max(0, rect.Size.Height-top-border.Bottom-padding.Bottom-bars.Height)
	return view.logicalRect(rect), true
}

// HitTest walks the render tree at point (x, y) and returns the topmost
// event target at that position. It tests overlays (topmost-first) before
// falling through to the main tree. Returns nil when no target is hit.
func (view *RenderView) HitTest(x, y float32) event.EventTarget {
	view.EnsureFreshLayout()
	p := layout.Pt(view.unit(x), view.unit(y))

	// Walk overlays from the end (topmost) to start.
	overlays := view.Tree.Overlays()
	for _, ov := range slices.Backward(overlays) {

		offset := ov.Offset()
		localP := layout.Point{
			X: p.X - offset.X,
			Y: p.Y - offset.Y,
		}
		if hit := view.hitTestFragment(ov.Fragment(), localP); hit != nil {
			return hit.EventTarget()
		}
	}
	// Fall through to the main tree.
	offset := view.RootOffset()
	localP := layout.Point{
		X: p.X - offset.X,
		Y: p.Y - offset.Y,
	}
	if hit := view.hitTestFragment(view.Tree.Fragment(), localP); hit != nil {
		return hit.EventTarget()
	}
	return nil
}

// hitTestFragment walks the immutable layout Fragment tree and returns the deepest
// render.Object whose computed bounds contain p. p is in the local coordinate space
// of the given fragment.
func (view *RenderView) hitTestFragment(frag *layout.Fragment, p layout.Point) render.Object {
	if frag == nil {
		return nil
	}
	// Optimized point-in-rect check for (0,0,width,height)
	if p.X < 0 || p.Y < 0 || p.X >= frag.Size.Width || p.Y >= frag.Size.Height {
		return nil
	}

	// ── Account for Scroll Translation ───────────────────────────────────────
	var scrollX, scrollY layout.Unit
	if frag.Node != nil {
		if el, ok := frag.Node.LogicalNode().(dom.Element); ok {
			s := frag.Node.LayoutStyle()
			if s.OverflowX.IsScrollable() || s.OverflowY.IsScrollable() {
				rawX, rawY := el.Scroll()
				maxSX, maxSY := layout.MaxScroll(frag)
				scrollX = layout.Unit(max(0, min(rawX*view.QuantumScale, float32(maxSX))))
				scrollY = layout.Unit(max(0, min(rawY*view.QuantumScale, float32(maxSY))))
			}
		}
	}

	// Walk children in reverse paint order (last child is topmost).
	for _, link := range slices.Backward(frag.Children) {

		// Translate point into child's coordinate space, accounting for scroll.
		childPoint := layout.Point{
			X: p.X - link.Offset.X + scrollX,
			Y: p.Y - link.Offset.Y + scrollY,
		}
		if hit := view.hitTestFragment(link.Fragment, childPoint); hit != nil {
			return hit
		}
	}
	if ro, ok := frag.Node.(render.Object); ok {
		return ro
	}
	return nil
}
