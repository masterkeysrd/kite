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

// LayoutView supplies text geometry and visibility for document input.
type LayoutView interface {
	text.CaretView
	IsRendered(dom.Node) bool
	NodeAtPoint(x, y float32) (dom.Node, int)
}

var _ LayoutView = (*DocumentView[struct{}, struct{}, int])(nil)
var _ dom.View = (*DocumentView[struct{}, struct{}, int])(nil)

// PointHit is the unified result of a single reverse-paint-order hit-test walk.
type PointHit struct {
	Target       event.EventTarget
	Scrollbar    ScrollbarHit
	HasScrollbar bool
}

// ScrollbarQuery describes a scrollbar candidate in logical viewport units.
type ScrollbarQuery struct {
	Object             render.Object
	Element            dom.Element
	Fragment           *layout.Fragment
	Bounds, Clip       geom.Rect
	Point, Offset, Max geom.Point
}

// DocumentView projects pipeline layout into logical coordinates for DOM queries and input.
type DocumentView[S any, C comparable, Surf comparable] struct {
	pipeline *Pipeline[S, C, Surf]

	cachedHitValid  bool
	cachedHitX      float32
	cachedHitY      float32
	cachedHitTarget event.EventTarget
}

// EnsureFreshLayout synchronizes pending geometry without painting.
func (view *DocumentView[S, C, Surf]) EnsureFreshLayout() {
	view.pipeline.EnsureFreshLayout()
}

func (view *DocumentView[S, C, Surf]) rootOffset() layout.Point {
	if offset := view.pipeline.RootOffset; offset != nil {
		return offset()
	}
	return layout.Point{}
}

// GetBoundingClientRect returns the scrolled border box in logical units.
func (view *DocumentView[S, C, Surf]) GetBoundingClientRect(n dom.Node) (geom.Rect, bool) {
	rect, ok := view.LayoutBounds(n)
	return view.logicalRect(rect), ok
}

// LayoutBounds returns the scrolled border box in layout quanta.
func (view *DocumentView[S, C, Surf]) LayoutBounds(n dom.Node) (layout.Rect, bool) {
	rect, _, ok := view.ScrolledBounds(n)
	return rect, ok
}

// GetLayoutStyle returns the mapped object's layout style, or nil.
func (view *DocumentView[S, C, Surf]) GetLayoutStyle(n dom.Node) *layout.Style {
	if ro := view.pipeline.RenderObject(n); ro != nil {
		return ro.LayoutStyle()
	}
	return nil
}

// GetSize returns the fragment size in logical units.
func (view *DocumentView[S, C, Surf]) GetSize(n dom.Node) (geom.Size, bool) {
	frag := view.GetFragment(n)
	if frag == nil {
		return geom.Size{}, false
	}

	return view.logicalSize(frag.Size), true
}

// GetFragment returns the current fragment, or nil for an unmapped node.
func (view *DocumentView[S, C, Surf]) GetFragment(n dom.Node) *layout.Fragment {
	view.EnsureFreshLayout()
	ro := view.pipeline.RenderObject(n)
	if ro == nil {
		return nil
	}
	return ro.Fragment()
}

// ScrollbarSize returns the logical space reserved for scrollbars.
func (view *DocumentView[S, C, Surf]) ScrollbarSize(n dom.Node) geom.Size {
	if frag := view.GetFragment(n); frag != nil {
		return view.logicalSize(frag.ScrollbarSize())
	}
	return geom.Size{}
}

// GetMaxScroll returns horizontal and vertical scroll limits in logical units.
func (view *DocumentView[S, C, Surf]) GetMaxScroll(n dom.Node) (x, y float32) {
	view.EnsureFreshLayout()
	ro := view.pipeline.RenderObject(n)
	if ro == nil {
		return 0, 0
	}
	sx, sy := ro.MaxScroll()
	return view.logical(sx), view.logical(sy)
}

// GetCaretPosition maps an offset to content-relative logical coordinates.
func (view *DocumentView[S, C, Surf]) GetCaretPosition(n dom.Node, offset int) (geom.Point, bool) {
	frag := view.GetFragment(n)
	if frag == nil {
		return geom.Point{}, false
	}
	x, y, ok := view.pipeline.TextHitTester.PositionForOffset(frag, offset)
	return geom.Point{X: view.logical(x), Y: view.logical(y)}, ok
}

// MoveCursorVertically retains the horizontal position on the destination line.
func (view *DocumentView[S, C, Surf]) MoveCursorVertically(
	n dom.Node, offset, delta int, pos geom.Point,
) int {
	frag := view.GetFragment(n)
	if frag == nil {
		return offset
	}
	y := view.unit(pos.Y)
	for i, line := range frag.Children {
		if y < line.Offset.Y || y >= line.Offset.Y+line.Fragment.Size.Height {
			continue
		}
		next := i + delta
		if next < 0 || next >= len(frag.Children) {
			return offset
		}
		point := layout.Pt(view.unit(pos.X), frag.Children[next].Offset.Y)
		return view.pipeline.TextHitTester.OffsetAtPoint(frag, point)
	}
	return offset
}

// ByteOffsetAtPoint maps content-relative logical coordinates to a byte offset.
func (view *DocumentView[S, C, Surf]) ByteOffsetAtPoint(n dom.Node, x, y float32) int {
	frag := view.GetFragment(n)
	if frag == nil {
		return 0
	}
	return view.pipeline.TextHitTester.OffsetAtPoint(frag, layout.Pt(view.unit(x), view.unit(y)))
}

// NodeAtPoint returns the nearest text position as a node and rune offset.
func (view *DocumentView[S, C, Surf]) NodeAtPoint(x, y float32) (dom.Node, int) {
	view.EnsureFreshLayout()

	// Check overlays first in reverse order (top-most overlay first)
	point := layout.Pt(view.unit(x), view.unit(y))
	overlays := view.pipeline.View.Overlays()
	for _, overlay := range slices.Backward(overlays) {
		offset := overlay.Offset()
		frag := overlay.Fragment()
		if frag != nil {
			bounds := layout.Rect{Origin: offset, Size: frag.Size}
			if bounds.Contains(point) {
				node, runeOffset, ok := view.textPositionAtPoint(frag, offset, bounds, point)
				if ok {
					return node, runeOffset
				}
				local := layout.Pt(point.X-offset.X, point.Y-offset.Y)
				byteOffset := view.pipeline.TextHitTester.OffsetAtPoint(frag, local)
				if ln := overlay.LogicalNode(); ln != nil {
					return internaldom.FindNodeAtByteOffset(ln, byteOffset)
				}
			}
		}
	}

	root := view.pipeline.View.Fragment()
	if root == nil {
		return nil, 0
	}
	offset := view.rootOffset()
	clip := layout.InfiniteRect()
	if vp := view.pipeline.View.ViewportSize(); vp.Width > 0 && vp.Height > 0 {
		clip = layout.Rect{
			Origin: offset,
			Size:   layout.Size{Width: layout.Unit(vp.Width), Height: layout.Unit(vp.Height)},
		}
	}
	if node, runeOffset, ok := view.textPositionAtPoint(root, offset, clip, point); ok {
		return node, runeOffset
	}
	local := layout.Pt(point.X-offset.X, point.Y-offset.Y)
	byteOffset := view.pipeline.TextHitTester.OffsetAtPoint(root, local)
	return internaldom.FindNodeAtByteOffset(view.pipeline.Document, byteOffset)
}

type textPointHit struct {
	point  layout.Point
	node   dom.TextNode
	frag   *layout.Fragment
	origin layout.Point
	dy, dx int64
	found  bool
}

func (view *DocumentView[S, C, Surf]) textPositionAtPoint(
	root *layout.Fragment,
	origin layout.Point,
	clip layout.Rect,
	point layout.Point,
) (dom.Node, int, bool) {
	if root == nil {
		return nil, 0, false
	}
	best := textPointHit{point: point, dy: math.MaxInt64, dx: math.MaxInt64}
	view.findNearestTextFragment(root, origin, clip, &best)
	if !best.found {
		return nil, 0, false
	}

	startRunes, _ := countNodeRunesBefore(root, best.node, best.frag)
	local := layout.Pt(point.X-best.origin.X, point.Y-best.origin.Y)
	localBytes := view.pipeline.TextHitTester.OffsetAtPoint(best.frag, local)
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

func (view *DocumentView[S, C, Surf]) findNearestTextFragment(
	frag *layout.Fragment,
	pos layout.Point,
	activeClip layout.Rect,
	best *textPointHit,
) {
	point := best.point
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
						point:  point,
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

	childOrigin, newClip := frag.ChildViewportAtScale(pos, activeClip, view.pipeline.QuantumScale)
	if newClip.Size.Width <= 0 || newClip.Size.Height <= 0 {
		return
	}
	for _, child := range frag.Children {
		childPos := layout.Point{
			X: childOrigin.X + child.Offset.X,
			Y: childOrigin.Y + child.Offset.Y,
		}
		view.findNearestTextFragment(child.Fragment, childPos, newClip, best)
	}
}

func countNodeRunesBefore(
	frag *layout.Fragment, target dom.TextNode, stop *layout.Fragment,
) (int, bool) {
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

// GetScrolledAbsoluteBounds returns the border box and clip in logical units.
func (view *DocumentView[S, C, Surf]) GetScrolledAbsoluteBounds(
	n dom.Node,
) (geom.Rect, geom.Rect, bool) {
	rect, clip, ok := view.ScrolledBounds(n)
	return view.logicalRect(rect), view.logicalRect(clip), ok
}

// ScrolledBounds returns the border box and active clip in layout quanta.
func (view *DocumentView[S, C, Surf]) ScrolledBounds(n dom.Node) (layout.Rect, layout.Rect, bool) {
	view.EnsureFreshLayout()
	ro := view.pipeline.RenderObject(n)
	if ro == nil {
		return layout.Rect{}, layout.Rect{}, false
	}

	var ancestors [16]layout.Node
	path := ancestors[:0]
	for curr := ro; curr != nil; curr = curr.Parent() {
		path = append(path, curr)
	}

	for _, overlay := range view.pipeline.View.Overlays() {
		if frag := overlay.Fragment(); frag != nil {
			scale := view.pipeline.QuantumScale
			rect, clip, found := layout.ScrolledBoundsAtScale(frag, ro, path, scale)
			if found {
				rect = rect.Translate(overlay.Offset())
				clip = clip.Translate(overlay.Offset())
				return rect, clip, true
			}
		}
	}

	root := view.pipeline.View.Fragment()
	if root == nil {
		return layout.Rect{}, layout.Rect{}, false
	}
	rect, clip, found := layout.ScrolledBoundsAtScale(root, ro, path, view.pipeline.QuantumScale)
	if found {
		offset := view.rootOffset()
		rect = rect.Translate(offset)
		clip = clip.Translate(offset)
	}
	return rect, clip, found
}

// ViewportSize returns the viewport dimensions in logical units.
func (view *DocumentView[S, C, Surf]) ViewportSize() geom.Size {
	size := view.pipeline.View.ViewportSize()
	scale := view.pipeline.QuantumScale
	return geom.Size{Width: size.Width / scale, Height: size.Height / scale}
}

// LayoutVersion returns the pipeline's committed frame version.
func (view *DocumentView[S, C, Surf]) LayoutVersion() uint64 {
	return view.pipeline.LayoutVersion()
}

func (view *DocumentView[S, C, Surf]) unit(value float32) layout.Unit {
	return layout.Unit(value * view.pipeline.QuantumScale)
}
func (view *DocumentView[S, C, Surf]) logical(value layout.Unit) float32 {
	return float32(value) / view.pipeline.QuantumScale
}
func (view *DocumentView[S, C, Surf]) logicalSize(size layout.Size) geom.Size {
	return geom.Size{Width: view.logical(size.Width), Height: view.logical(size.Height)}
}
func (view *DocumentView[S, C, Surf]) logicalRect(rect layout.Rect) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{X: view.logical(rect.Origin.X), Y: view.logical(rect.Origin.Y)},
		Size:   view.logicalSize(rect.Size),
	}
}

// IsRendered reports whether the node has a visible layout style.
func (view *DocumentView[S, C, Surf]) IsRendered(n dom.Node) bool {
	view.EnsureFreshLayout()
	ro := view.pipeline.RenderObject(n)
	return ro != nil && ro.LayoutStyle().Display != layout.DisplayNone
}

// GetContentRect excludes borders, padding, and reserved scrollbar space.
func (view *DocumentView[S, C, Surf]) GetContentRect(n dom.Node) (geom.Rect, bool) {
	rect, ok := view.LayoutBounds(n)
	if !ok {
		return geom.Rect{}, false
	}
	ro := view.pipeline.RenderObject(n)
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
func (view *DocumentView[S, C, Surf]) CacheHitTarget(x, y float32, target event.EventTarget) {
	view.cachedHitValid = true
	view.cachedHitX = x
	view.cachedHitY = y
	view.cachedHitTarget = target
}

// ClearHitCache invalidates any cached hit target stored by CacheHitTarget.
func (view *DocumentView[S, C, Surf]) ClearHitCache() {
	view.cachedHitValid = false
	view.cachedHitTarget = nil
}

// HitTest walks the render tree at point (x, y) and returns the topmost
// event target at that position. It tests overlays (topmost-first) before
// falling through to the main tree. Returns nil when no target is hit.
func (view *DocumentView[S, C, Surf]) HitTest(x, y float32) event.EventTarget {
	if view.cachedHitValid && view.cachedHitX == x && view.cachedHitY == y {
		return view.cachedHitTarget
	}
	return view.HitTestPoint(x, y).Target
}

// HitTestScrollbar resolves only the scrollbar portion of HitTestPoint at (x, y).
func (view *DocumentView[S, C, Surf]) HitTestScrollbar(x, y float32) (ScrollbarHit, bool) {
	hit := view.HitTestPoint(x, y)
	return hit.Scrollbar, hit.HasScrollbar
}

type hitContext struct {
	ptU           layout.Point
	pt            geom.Point
	scale         float32
	invScale      float32
	hasTransforms bool
	canPrune      func(render.Object) bool
}

// HitTestPoint performs a single reverse-paint-order walk over overlays and
// the main fragment tree, returning both the topmost DOM EventTarget and any
// visible scrollbar hit at (x, y) in logical viewport coordinates.
func (view *DocumentView[S, C, Surf]) HitTestPoint(x, y float32) PointHit {
	view.EnsureFreshLayout()
	p := view.pipeline
	scale := p.QuantumScale
	dirty := p.View.HasDirty(paintFlags)
	hctx := hitContext{
		ptU:      layout.Pt(layout.Unit(x*scale), layout.Unit(y*scale)),
		pt:       geom.Point{X: x, Y: y},
		scale:    scale,
		invScale: 1 / scale,
		hasTransforms: p.TransformOffset != nil &&
			(dirty || p.HasAnyTransform == nil || p.HasAnyTransform()),
	}
	if !dirty {
		hctx.canPrune = p.CanPruneSubtree
	}

	vpSize := view.pipeline.View.ViewportSize()
	vpW, vpH := layout.Unit(vpSize.Width), layout.Unit(vpSize.Height)
	if vpW <= 0 || vpH <= 0 {
		if root := view.pipeline.View.Fragment(); root != nil {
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
	overlays := view.pipeline.View.Overlays()
	for _, ov := range slices.Backward(overlays) {
		hit, covered := view.hitTestPointFragment(ov.Fragment(), ov.Offset(), activeClip, &hctx)
		if covered {
			return hit
		}
	}

	// Fall through to the main tree.
	rootOff := view.rootOffset()
	hit, _ := view.hitTestPointFragment(p.View.Fragment(), rootOff, activeClip, &hctx)
	return hit
}

func (view *DocumentView[S, C, Surf]) hitTestPointFragment(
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
		if tr := view.pipeline.TransformOffset(ro, size); tr.X != 0 || tr.Y != 0 {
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
		if !inBounds && (!hctx.hasTransforms || (hctx.canPrune != nil && hctx.canPrune(ro))) {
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
		port := &view.pipeline.Port
		if port.ScrollOffset != nil {
			sx, sy, maxX, maxY = port.ScrollOffset(ro, el, frag)
		} else if el != nil && ls != nil &&
			(ls.OverflowX.IsScrollable() || ls.OverflowY.IsScrollable() || hasBar) {
			rawX, rawY := el.Scroll()
			if rawX != 0 || rawY != 0 || (hasBar && port.ScrollbarHitTest != nil) {
				mx, my := layout.MaxScroll(frag)
				maxX, maxY = float32(mx)*hctx.invScale, float32(my)*hctx.invScale
				if ls.OverflowX.IsScrollable() || ls.OverflowY.IsScrollable() {
					sx = min(max(0, rawX), maxX)
					sy = min(max(0, rawY), maxY)
				}
			}
		}

		if port.ScrollbarHitTest != nil && el != nil && (maxX > 0 || maxY > 0) {
			bounds := layout.Rect{Origin: origin, Size: frag.Size}
			if activeClip.Overlaps(bounds) {
				query := ScrollbarQuery{
					Object: ro, Element: el, Fragment: frag,
					Bounds: view.logicalRect(bounds), Clip: view.logicalRect(activeClip),
					Point: hctx.pt, Offset: geom.Point{X: sx, Y: sy},
					Max: geom.Point{X: maxX, Y: maxY},
				}
				if sbHit, ok := port.ScrollbarHitTest(query); ok {
					return PointHit{
						Target: ro.EventTarget(), Scrollbar: sbHit, HasScrollbar: true,
					}, true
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
				if ptU.X < cx || ptU.Y < cy ||
					ptU.X >= cx+cf.Size.Width || ptU.Y >= cy+cf.Size.Height {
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
			} else if hctx.canPrune != nil {
				if cro, ok := cf.Node.(render.Object); ok && hctx.canPrune(cro) {
					if ptU.X < cx || ptU.Y < cy ||
						ptU.X >= cx+cf.Size.Width || ptU.Y >= cy+cf.Size.Height {
						continue
					}
				}
			}
			hit, covered := view.hitTestPointFragment(cf, layout.Pt(cx, cy), childClip, hctx)
			if covered {
				return hit, true
			}
		}
	}

	if inBounds && ro != nil && !frag.IsLineBox {
		return PointHit{Target: ro.EventTarget()}, true
	}
	return PointHit{}, false
}
