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

// PointHit is the unified result of a single reverse-paint-order hit-test walk.
type PointHit struct {
	Target       event.EventTarget
	Scrollbar    ScrollbarHit
	HasScrollbar bool
}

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

	// TransformOffset optionally resolves a node's paint-time translation in
	// logical units (e.g. GFX CSS transform: translate).
	TransformOffset func(ro render.Object, size geom.Size) geom.Point

	// HasAnyTransform optionally reports whether any node in the current tree
	// may have a non-zero paint-time transform. When it returns false,
	// HitTestPoint takes the fast integer-pruned path without per-node hooks.
	HasAnyTransform func() bool

	// CanPruneSubtree optionally reports whether a node and its descendants
	// have no paint-time transforms and may be pruned outside its border-box.
	// When nil, pruning is always allowed when HasAnyTransform is false.
	CanPruneSubtree func(ro render.Object) bool

	// ScrollOffset optionally resolves a node's clamped scroll offset and max
	// scroll extents in logical units. When nil, RenderView computes it from
	// layout.Style.Overflow* and layout.MaxScroll.
	ScrollOffset func(ro render.Object, el dom.Element, f *layout.Fragment) (sx, sy, maxX, maxY float32)

	// ScrollbarHitTest optionally checks whether pt (in logical viewport
	// coordinates, clipped to activeClip) hits a visible scrollbar on f.
	ScrollbarHitTest func(
		ro render.Object,
		el dom.Element,
		f *layout.Fragment,
		bounds geom.Rect,
		activeClip geom.Rect,
		pt geom.Point,
		sx, sy, maxX, maxY float32,
	) (ScrollbarHit, bool)

	cachedHitValid  bool
	cachedHitX      float32
	cachedHitY      float32
	cachedHitTarget event.EventTarget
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
	node   dom.TextNode
	frag   *layout.Fragment
	origin layout.Point
	dy, dx int64
	found  bool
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

// CacheHitTarget caches the DOM EventTarget resolved by a prior HitTestPoint
// call so a subsequent HitTest(x, y) from the event synthesizer reuses it
// without walking the fragment tree a second time.
func (view *RenderView) CacheHitTarget(x, y float32, target event.EventTarget) {
	view.cachedHitValid = true
	view.cachedHitX = x
	view.cachedHitY = y
	view.cachedHitTarget = target
}

// ClearHitCache invalidates any cached hit target stored by CacheHitTarget.
func (view *RenderView) ClearHitCache() {
	view.cachedHitValid = false
	view.cachedHitTarget = nil
}

// HitTest walks the render tree at point (x, y) and returns the topmost
// event target at that position. It tests overlays (topmost-first) before
// falling through to the main tree. Returns nil when no target is hit.
func (view *RenderView) HitTest(x, y float32) event.EventTarget {
	if view.cachedHitValid && view.cachedHitX == x && view.cachedHitY == y {
		return view.cachedHitTarget
	}
	return view.HitTestPoint(x, y).Target
}

// HitTestScrollbar resolves only the scrollbar portion of HitTestPoint at (x, y).
func (view *RenderView) HitTestScrollbar(x, y float32) (ScrollbarHit, bool) {
	hit := view.HitTestPoint(x, y)
	return hit.Scrollbar, hit.HasScrollbar
}

type hitContext struct {
	ptU           layout.Point
	pt            geom.Point
	scale         float32
	invScale      float32
	hasTransforms bool
}

// HitTestPoint performs a single reverse-paint-order walk over overlays and
// the main fragment tree, returning both the topmost DOM EventTarget and any
// visible scrollbar hit at (x, y) in logical viewport coordinates.
func (view *RenderView) HitTestPoint(x, y float32) PointHit {
	view.EnsureFreshLayout()
	if view.Tree == nil {
		return PointHit{}
	}

	scale := view.QuantumScale
	if scale <= 0 {
		scale = 1
	}
	hctx := hitContext{
		ptU:           layout.Pt(layout.Unit(x*scale), layout.Unit(y*scale)),
		pt:            geom.Point{X: x, Y: y},
		scale:         scale,
		invScale:      1 / scale,
		hasTransforms: view.TransformOffset != nil && (view.HasAnyTransform == nil || view.HasAnyTransform()),
	}

	vpSize := view.Tree.ViewportSize()
	vpW, vpH := layout.Unit(vpSize.Width), layout.Unit(vpSize.Height)
	if vpW <= 0 || vpH <= 0 {
		if root := view.Tree.Fragment(); root != nil {
			vpW, vpH = root.Size.Width, root.Size.Height
		}
	}

	var activeClip layout.Rect
	if vpW > 0 && vpH > 0 {
		if hctx.ptU.X < 0 || hctx.ptU.Y < 0 || hctx.ptU.X >= vpW || hctx.ptU.Y >= vpH {
			return PointHit{}
		}
		activeClip = layout.Rect{Size: layout.Size{Width: vpW, Height: vpH}}
	} else {
		const inf = layout.InfiniteBlockSize
		activeClip = layout.Rect{
			Origin: layout.Point{X: -inf, Y: -inf},
			Size:   layout.Size{Width: 2 * inf, Height: 2 * inf},
		}
	}

	// Walk overlays from the end (topmost) to start.
	overlays := view.Tree.Overlays()
	for _, ov := range slices.Backward(overlays) {
		if hit, covered := view.hitTestPointFragment(ov.Fragment(), ov.Offset(), activeClip, &hctx); covered {
			return hit
		}
	}

	// Fall through to the main tree.
	var rootOff layout.Point
	if view.RootOffset != nil {
		rootOff = view.RootOffset()
	}
	hit, _ := view.hitTestPointFragment(view.Tree.Fragment(), rootOff, activeClip, &hctx)
	return hit
}

func (view *RenderView) hitTestPointFragment(
	frag *layout.Fragment,
	origin layout.Point,
	activeClip layout.Rect,
	hctx *hitContext,
) (PointHit, bool) {
	if frag == nil {
		return PointHit{}, false
	}

	ptU := hctx.ptU
	ro, _ := frag.Node.(render.Object)
	childOrigin := origin

	if hctx.hasTransforms && ro != nil && !frag.IsLineBox {
		size := geom.Size{
			Width:  float32(frag.Size.Width) * hctx.invScale,
			Height: float32(frag.Size.Height) * hctx.invScale,
		}
		if tr := view.TransformOffset(ro, size); tr.X != 0 || tr.Y != 0 {
			tx := layout.Unit(math.Round(float64(tr.X * hctx.scale)))
			ty := layout.Unit(math.Round(float64(tr.Y * hctx.scale)))
			origin.X += tx
			origin.Y += ty
			childOrigin.X += tx
			childOrigin.Y += ty
		}
	}

	inBounds := ptU.X >= origin.X && ptU.Y >= origin.Y &&
		ptU.X < origin.X+frag.Size.Width && ptU.Y < origin.Y+frag.Size.Height

	// Leaf fragments (including text runs) have no children or scrollable overflow.
	// Invariant: activeClip always contains ptU.
	if len(frag.Children) == 0 {
		if inBounds && ro != nil && !frag.IsLineBox {
			return PointHit{Target: ro.EventTarget()}, true
		}
		return PointHit{}, false
	}

	var ls *layout.Style
	if ro != nil && !frag.IsLineBox {
		ls = ro.LayoutStyle()
	}
	clipX := ls != nil && ls.OverflowX != layout.OverflowVisible
	clipY := ls != nil && ls.OverflowY != layout.OverflowVisible
	clips := clipX || clipY
	hasBar := frag.HasScrollbarX || frag.HasScrollbarY

	if !clips && !hasBar {
		if !inBounds && (!hctx.hasTransforms || (view.CanPruneSubtree != nil && view.CanPruneSubtree(ro))) {
			return PointHit{}, false
		}
	} else if clipX && clipY && !inBounds {
		return PointHit{}, false
	}

	childClip := activeClip
	skipChildren := false

	if clips || hasBar {
		var el dom.Element
		if ro != nil {
			el, _ = ro.LogicalNode().(dom.Element)
		}
		var sx, sy, maxX, maxY float32
		if view.ScrollOffset != nil {
			sx, sy, maxX, maxY = view.ScrollOffset(ro, el, frag)
		} else if el != nil && ls != nil && (ls.OverflowX.IsScrollable() || ls.OverflowY.IsScrollable() || hasBar) {
			rawX, rawY := el.Scroll()
			if rawX != 0 || rawY != 0 || (hasBar && view.ScrollbarHitTest != nil) {
				mx, my := layout.MaxScroll(frag)
				maxX, maxY = float32(mx)*hctx.invScale, float32(my)*hctx.invScale
				if ls.OverflowX.IsScrollable() || ls.OverflowY.IsScrollable() {
					sx = min(max(0, rawX), maxX)
					sy = min(max(0, rawY), maxY)
				}
			}
		}

		if view.ScrollbarHitTest != nil && el != nil && (maxX > 0 || maxY > 0) {
			boundsU := layout.Rect{Origin: origin, Size: frag.Size}
			if activeClip.Overlaps(boundsU) {
				boundsF := geom.Rect{
					Origin: geom.Point{X: float32(origin.X) * hctx.invScale, Y: float32(origin.Y) * hctx.invScale},
					Size:   geom.Size{Width: float32(frag.Size.Width) * hctx.invScale, Height: float32(frag.Size.Height) * hctx.invScale},
				}
				clipF := geom.Rect{
					Origin: geom.Point{X: float32(activeClip.Origin.X) * hctx.invScale, Y: float32(activeClip.Origin.Y) * hctx.invScale},
					Size:   geom.Size{Width: float32(activeClip.Size.Width) * hctx.invScale, Height: float32(activeClip.Size.Height) * hctx.invScale},
				}
				if sbHit, ok := view.ScrollbarHitTest(ro, el, frag, boundsF, clipF, hctx.pt, sx, sy, maxX, maxY); ok {
					return PointHit{Target: ro.EventTarget(), Scrollbar: sbHit, HasScrollbar: true}, true
				}
			}
		}

		if clips {
			bw := ls.BorderWidth
			pad := ls.Padding
			sbSize := frag.ScrollbarSize()
			insetL := bw.Left + pad.Left
			insetT := bw.Top + pad.Top
			insetR := bw.Right + pad.Right + sbSize.Width
			insetB := bw.Bottom + pad.Bottom + sbSize.Height

			var clip layout.Rect
			if clipX {
				clip.Origin.X = origin.X + insetL
				clip.Size.Width = max(0, frag.Size.Width-insetL-insetR)
			} else {
				clip.Origin.X = activeClip.Origin.X
				clip.Size.Width = activeClip.Size.Width
			}
			if clipY {
				clip.Origin.Y = origin.Y + insetT
				clip.Size.Height = max(0, frag.Size.Height-insetT-insetB)
			} else {
				clip.Origin.Y = activeClip.Origin.Y
				clip.Size.Height = activeClip.Size.Height
			}
			childClip = activeClip.Intersect(clip)
			if childClip.Size.Width <= 0 || childClip.Size.Height <= 0 || !childClip.Contains(ptU) {
				skipChildren = true
			}
		}
		if sx != 0 {
			childOrigin.X -= layout.Unit(math.Round(float64(sx * hctx.scale)))
		}
		if sy != 0 {
			childOrigin.Y -= layout.Unit(math.Round(float64(sy * hctx.scale)))
		}
	}

	if !skipChildren {
		for _, link := range slices.Backward(frag.Children) {
			cf := link.Fragment
			if cf == nil {
				continue
			}
			cx := childOrigin.X + link.Offset.X
			cy := childOrigin.Y + link.Offset.Y
			if !hctx.hasTransforms {
				if ptU.X < cx || ptU.Y < cy || ptU.X >= cx+cf.Size.Width || ptU.Y >= cy+cf.Size.Height {
					continue
				}
				if len(cf.Children) == 0 {
					if !cf.IsLineBox {
						if cro, ok := cf.Node.(render.Object); ok {
							return PointHit{Target: cro.EventTarget()}, true
						}
					}
					continue
				}
			} else if view.CanPruneSubtree != nil {
				if cro, ok := cf.Node.(render.Object); ok && view.CanPruneSubtree(cro) {
					if ptU.X < cx || ptU.Y < cy || ptU.X >= cx+cf.Size.Width || ptU.Y >= cy+cf.Size.Height {
						continue
					}
				}
			}
			if hit, covered := view.hitTestPointFragment(cf, layout.Pt(cx, cy), childClip, hctx); covered {
				return hit, true
			}
		}
	}

	if inBounds && ro != nil && !frag.IsLineBox {
		return PointHit{Target: ro.EventTarget()}, true
	}
	return PointHit{}, false
}
