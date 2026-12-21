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

// InputLayout supplies geometry for input on the document loop.
type InputLayout interface {
	text.CaretLayout
	// IsRendered reports whether the node has a visible layout style.
	IsRendered(dom.Node) bool
	// NodeAtPoint returns the text position at logical coordinates, or nil and zero.
	NodeAtPoint(x, y float32) (dom.Node, int)
	// EffectiveUserSelect resolves the user-select value that applies to a node.
	EffectiveUserSelect(dom.Node) layout.UserSelect
	// UserSelectAllRoot returns the outermost element whose content a click
	// inside n selects as a whole, or nil when n is not under user-select: all.
	UserSelectAllRoot(dom.Node) dom.Node
}

var _ InputLayout = (*DocumentLayout[struct{}, struct{}, int])(nil)
var _ internaldom.Geometry = (*DocumentLayout[struct{}, struct{}, int])(nil)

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

// DocumentLayout reads geometry from pipeline fragments for browser-style
// layout queries and input. It converts layout quanta to logical port units.
type DocumentLayout[S any, C comparable, Surf comparable] struct {
	pipeline *Pipeline[S, C, Surf]

	cachedHitValid  bool
	cachedHitX      float32
	cachedHitY      float32
	cachedHitTarget event.EventTarget
}

// SyncDragGhost mirrors the drag preview of session onto view. A running drag
// with a rendered preview element sets it, anything else clears it. It
// reports whether the preview is shown.
func (dl *DocumentLayout[S, C, Surf]) SyncDragGhost(
	view *render.RenderView,
	session *DragSession,
) bool {
	if view == nil {
		return false
	}

	ghost, ok := session.Ghost()
	if !ok {
		view.ClearDragGhost()

		return false
	}

	ro := dl.pipeline.RenderObject(ghost.Element)
	if ro == nil {
		view.ClearDragGhost()

		return false
	}

	origin := layout.Pt(dl.unit(ghost.Origin.X), dl.unit(ghost.Origin.Y))
	view.SetDragGhost(ro, origin, ghost.Opacity)

	return true
}

// EnsureFreshLayout synchronizes pending geometry without painting.
func (dl *DocumentLayout[S, C, Surf]) EnsureFreshLayout() {
	dl.pipeline.EnsureFreshLayout()
}

func (dl *DocumentLayout[S, C, Surf]) rootOffset() layout.Point {
	if offset := dl.pipeline.RootOffset; offset != nil {
		return offset()
	}
	return layout.Point{}
}

// LayoutBounds returns the scrolled border box in layout quanta.
func (dl *DocumentLayout[S, C, Surf]) LayoutBounds(n dom.Node) (layout.Rect, bool) {
	rect, _, ok := dl.ScrolledBounds(n)
	return rect, ok
}

// GetLayoutStyle returns the mapped object's layout style, or nil.
func (dl *DocumentLayout[S, C, Surf]) GetLayoutStyle(n dom.Node) *layout.Style {
	if ro := dl.pipeline.RenderObject(n); ro != nil {
		return ro.LayoutStyle()
	}
	return nil
}

// Size returns the fragment size in logical units.
func (dl *DocumentLayout[S, C, Surf]) Size(n dom.Node) (geom.Size, bool) {
	frag := dl.GetFragment(n)
	if frag == nil {
		return geom.Size{}, false
	}

	return dl.logicalSize(frag.Size), true
}

// GetFragment returns the current fragment, or nil for an unmapped node.
func (dl *DocumentLayout[S, C, Surf]) GetFragment(n dom.Node) *layout.Fragment {
	dl.EnsureFreshLayout()
	ro := dl.pipeline.RenderObject(n)
	if ro == nil {
		return nil
	}
	return ro.Fragment()
}

// ScrollbarSize returns the logical space reserved for scrollbars.
func (dl *DocumentLayout[S, C, Surf]) ScrollbarSize(n dom.Node) geom.Size {
	if frag := dl.GetFragment(n); frag != nil {
		return dl.logicalSize(frag.ScrollbarSize())
	}
	return geom.Size{}
}

// MaxScroll returns horizontal and vertical scroll limits in logical units.
func (dl *DocumentLayout[S, C, Surf]) MaxScroll(n dom.Node) (x, y float32) {
	dl.EnsureFreshLayout()
	ro := dl.pipeline.RenderObject(n)
	if ro == nil {
		return 0, 0
	}
	sx, sy := ro.MaxScroll()
	return dl.logical(sx), dl.logical(sy)
}

// GetCaretPosition maps an offset to content-relative logical coordinates.
func (dl *DocumentLayout[S, C, Surf]) GetCaretPosition(n dom.Node, offset int) (geom.Point, bool) {
	frag := dl.GetFragment(n)
	if frag == nil {
		return geom.Point{}, false
	}
	x, y, ok := dl.pipeline.TextHitTester.PositionForOffset(frag, offset)
	return geom.Point{X: dl.logical(x), Y: dl.logical(y)}, ok
}

// MoveCursorVertically retains the horizontal position on the destination line.
func (dl *DocumentLayout[S, C, Surf]) MoveCursorVertically(
	n dom.Node, offset, delta int, pos geom.Point,
) int {
	frag := dl.GetFragment(n)
	if frag == nil {
		return offset
	}
	y := dl.unit(pos.Y)
	for i, line := range frag.Children {
		if y < line.Offset.Y || y >= line.Offset.Y+line.Fragment.Size.Height {
			continue
		}
		next := i + delta
		if next < 0 || next >= len(frag.Children) {
			return offset
		}
		point := layout.Pt(dl.unit(pos.X), frag.Children[next].Offset.Y)
		return dl.pipeline.TextHitTester.OffsetAtPoint(frag, point)
	}
	return offset
}

// ByteOffsetAtPoint maps content-relative logical coordinates to a byte offset.
func (dl *DocumentLayout[S, C, Surf]) ByteOffsetAtPoint(n dom.Node, x, y float32) int {
	frag := dl.GetFragment(n)
	if frag == nil {
		return 0
	}
	return dl.pipeline.TextHitTester.OffsetAtPoint(frag, layout.Pt(dl.unit(x), dl.unit(y)))
}

// NodeAtPoint returns the nearest text position as a node and rune offset.
func (dl *DocumentLayout[S, C, Surf]) NodeAtPoint(x, y float32) (dom.Node, int) {
	dl.EnsureFreshLayout()

	// Check overlays first in reverse order (top-most overlay first)
	point := layout.Pt(dl.unit(x), dl.unit(y))
	overlays := dl.pipeline.View.Overlays()
	for _, overlay := range slices.Backward(overlays) {
		offset := overlay.Offset()
		frag := overlay.Fragment()
		if frag == nil {
			continue
		}
		bounds := layout.Rect{Origin: offset, Size: frag.Size}
		if !bounds.Contains(point) {
			continue
		}
		if node, runeOffset, ok := dl.textPositionAtPoint(frag, offset, bounds, point); ok {
			return node, runeOffset
		}
		if !hitEligible(overlay) {
			continue
		}
		local := layout.Pt(point.X-offset.X, point.Y-offset.Y)
		byteOffset := dl.pipeline.TextHitTester.OffsetAtPoint(frag, local)
		if ln := overlay.LogicalNode(); ln != nil && !internaldom.IsInert(ln) {
			return internaldom.FindNodeAtByteOffset(ln, byteOffset)
		}
	}

	root := dl.pipeline.View.Fragment()
	if root == nil {
		return nil, 0
	}
	offset := dl.rootOffset()
	clip := layout.InfiniteRect()
	if vp := dl.pipeline.View.ViewportSize(); vp.Width > 0 && vp.Height > 0 {
		clip = layout.Rect{
			Origin: offset,
			Size:   layout.Size{Width: layout.Unit(vp.Width), Height: layout.Unit(vp.Height)},
		}
	}
	if node, runeOffset, ok := dl.textPositionAtPoint(root, offset, clip, point); ok {
		return node, runeOffset
	}
	local := layout.Pt(point.X-offset.X, point.Y-offset.Y)
	byteOffset := dl.pipeline.TextHitTester.OffsetAtPoint(root, local)
	node, runeOffset := internaldom.FindNodeAtByteOffset(dl.pipeline.Document, byteOffset)
	if node != nil && internaldom.IsInert(node) {
		return nil, 0
	}

	return node, runeOffset
}

type textPointHit struct {
	point  layout.Point
	node   dom.TextNode
	frag   *layout.Fragment
	origin layout.Point
	dy, dx int64
	found  bool
	// modalOpen enables the full inert walk because a modal is on top.
	modalOpen bool
}

func (dl *DocumentLayout[S, C, Surf]) textPositionAtPoint(
	root *layout.Fragment,
	origin layout.Point,
	clip layout.Rect,
	point layout.Point,
) (dom.Node, int, bool) {
	if root == nil {
		return nil, 0, false
	}
	best := textPointHit{
		point:     point,
		dy:        math.MaxInt64,
		dx:        math.MaxInt64,
		modalOpen: internaldom.TopModal(dl.pipeline.Document) != nil,
	}
	dl.findNearestTextFragment(root, origin, clip, &best)
	if !best.found {
		return nil, 0, false
	}

	startRunes, _ := countNodeRunesBefore(root, best.node, best.frag)
	local := layout.Pt(point.X-best.origin.X, point.Y-best.origin.Y)
	localBytes := dl.pipeline.TextHitTester.OffsetAtPoint(best.frag, local)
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

func (dl *DocumentLayout[S, C, Surf]) findNearestTextFragment(
	frag *layout.Fragment,
	pos layout.Point,
	activeClip layout.Rect,
	best *textPointHit,
) {
	point := best.point
	if frag == nil {
		return
	}
	if ro, ok := frag.Node.(render.Object); ok && !frag.IsLineBox {
		if _, prune := objectInert(ro, best.modalOpen); prune {
			return
		}
	}

	considerText := func() {
		if len(frag.Text) == 0 || frag.Node == nil {
			return
		}
		if ro, ok := frag.Node.(render.Object); ok && !hitEligible(ro) {
			return
		}
		tn, ok := frag.Node.LogicalNode().(dom.TextNode)
		if !ok || tn == nil {
			return
		}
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

	considerText()

	childOrigin, newClip := frag.ChildViewportAtScale(pos, activeClip, dl.pipeline.QuantumScale)
	if newClip.Size.Width <= 0 || newClip.Size.Height <= 0 {
		return
	}
	for _, child := range frag.Children {
		childPos := layout.Point{
			X: childOrigin.X + child.Offset.X,
			Y: childOrigin.Y + child.Offset.Y,
		}
		dl.findNearestTextFragment(child.Fragment, childPos, newClip, best)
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
func (dl *DocumentLayout[S, C, Surf]) GetScrolledAbsoluteBounds(
	n dom.Node,
) (geom.Rect, geom.Rect, bool) {
	rect, clip, ok := dl.ScrolledBounds(n)
	return dl.logicalRect(rect), dl.logicalRect(clip), ok
}

// ScrolledBounds returns the border box and active clip in layout quanta.
func (dl *DocumentLayout[S, C, Surf]) ScrolledBounds(n dom.Node) (layout.Rect, layout.Rect, bool) {
	dl.EnsureFreshLayout()
	ro := dl.pipeline.RenderObject(n)
	if ro == nil {
		return layout.Rect{}, layout.Rect{}, false
	}

	var ancestors [16]layout.Node
	path := ancestors[:0]
	for curr := ro; curr != nil; curr = curr.Parent() {
		path = append(path, curr)
	}

	for _, overlay := range dl.pipeline.View.Overlays() {
		if frag := overlay.Fragment(); frag != nil {
			scale := dl.pipeline.QuantumScale
			rect, clip, found := layout.ScrolledBoundsAtScale(frag, ro, path, scale)
			if found {
				rect = rect.Translate(overlay.Offset())
				clip = clip.Translate(overlay.Offset())
				return rect, clip, true
			}
		}
	}

	root := dl.pipeline.View.Fragment()
	if root == nil {
		return layout.Rect{}, layout.Rect{}, false
	}
	rect, clip, found := layout.ScrolledBoundsAtScale(root, ro, path, dl.pipeline.QuantumScale)
	if found {
		offset := dl.rootOffset()
		rect = rect.Translate(offset)
		clip = clip.Translate(offset)
	}
	return rect, clip, found
}

// ViewportSize returns the viewport dimensions in logical units.
func (dl *DocumentLayout[S, C, Surf]) ViewportSize() geom.Size {
	size := dl.pipeline.View.ViewportSize()
	scale := dl.pipeline.QuantumScale
	return geom.Size{Width: size.Width / scale, Height: size.Height / scale}
}

// LayoutVersion returns the pipeline's committed frame version.
func (dl *DocumentLayout[S, C, Surf]) LayoutVersion() uint64 {
	return dl.pipeline.LayoutVersion()
}

func (dl *DocumentLayout[S, C, Surf]) unit(value float32) layout.Unit {
	return layout.Unit(value * dl.pipeline.QuantumScale)
}
func (dl *DocumentLayout[S, C, Surf]) logical(value layout.Unit) float32 {
	return float32(value) / dl.pipeline.QuantumScale
}
func (dl *DocumentLayout[S, C, Surf]) logicalSize(size layout.Size) geom.Size {
	return geom.Size{Width: dl.logical(size.Width), Height: dl.logical(size.Height)}
}
func (dl *DocumentLayout[S, C, Surf]) logicalRect(rect layout.Rect) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{X: dl.logical(rect.Origin.X), Y: dl.logical(rect.Origin.Y)},
		Size:   dl.logicalSize(rect.Size),
	}
}

// IsRendered reports whether the node has a visible layout style.
func (dl *DocumentLayout[S, C, Surf]) IsRendered(n dom.Node) bool {
	dl.EnsureFreshLayout()
	ro := dl.pipeline.RenderObject(n)
	if ro == nil {
		return false
	}
	for cur := ro; cur != nil; cur = cur.Parent() {
		if cur.LayoutStyle().Display == layout.DisplayNone {
			return false
		}
	}

	return ro.LayoutStyle().Visibility != layout.VisibilityHidden
}

// EffectiveUserSelect resolves the user-select value that applies to n by
// walking from n (or its parent for a text node) up to the nearest ancestor
// with a value other than auto. It returns auto when none declares one.
func (dl *DocumentLayout[S, C, Surf]) EffectiveUserSelect(n dom.Node) layout.UserSelect {
	if n == nil {
		return layout.UserSelectAuto
	}
	dl.EnsureFreshLayout()
	if n.Kind() == dom.KindText {
		n = n.Parent()
	}
	for cur := n; cur != nil; cur = cur.Parent() {
		if value := dl.userSelectOf(cur); value != layout.UserSelectAuto {
			return value
		}
	}

	return layout.UserSelectAuto
}

// UserSelectAllRoot returns the outermost element a click inside n selects as
// a whole. It starts at the element that gives n an effective value of all and
// climbs through ancestors that are also all, skipping auto ones.
func (dl *DocumentLayout[S, C, Surf]) UserSelectAllRoot(n dom.Node) dom.Node {
	if n == nil {
		return nil
	}
	dl.EnsureFreshLayout()
	if n.Kind() == dom.KindText {
		n = n.Parent()
	}

	var root dom.Node
	for cur := n; cur != nil; cur = cur.Parent() {
		value := dl.userSelectOf(cur)
		if value == layout.UserSelectAuto {
			continue
		}
		if value != layout.UserSelectAll {
			break
		}
		root = cur
	}

	return root
}

// IsUserSelectable reports whether the text of n may appear in a selection's
// string: n must be rendered and must not resolve to user-select: none.
func (dl *DocumentLayout[S, C, Surf]) IsUserSelectable(n dom.Node) bool {
	if n == nil {
		return false
	}
	if !dl.IsRendered(n) || internaldom.IsInert(n) {
		return false
	}

	return dl.EffectiveUserSelect(n) != layout.UserSelectNone
}

func (dl *DocumentLayout[S, C, Surf]) userSelectOf(n dom.Node) layout.UserSelect {
	ro := dl.pipeline.RenderObject(n)
	if ro == nil {
		return layout.UserSelectAuto
	}

	return ro.LayoutStyle().UserSelect
}

// ContentRect excludes borders, padding, and reserved scrollbar space.
func (dl *DocumentLayout[S, C, Surf]) ContentRect(n dom.Node) (geom.Rect, bool) {
	rect, ok := dl.LayoutBounds(n)
	if !ok {
		return geom.Rect{}, false
	}
	ro := dl.pipeline.RenderObject(n)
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
	return dl.logicalRect(rect), true
}

// CacheHitTarget caches the DOM EventTarget resolved by a prior HitTestPoint
// call so a subsequent HitTest(x, y) from the event synthesizer reuses it
// without walking the fragment tree a second time.
func (dl *DocumentLayout[S, C, Surf]) CacheHitTarget(x, y float32, target event.EventTarget) {
	dl.cachedHitValid = true
	dl.cachedHitX = x
	dl.cachedHitY = y
	dl.cachedHitTarget = target
}

// ClearHitCache invalidates any cached hit target stored by CacheHitTarget.
func (dl *DocumentLayout[S, C, Surf]) ClearHitCache() {
	dl.cachedHitValid = false
	dl.cachedHitTarget = nil
}

// HitTest walks the render tree at point (x, y) and returns the topmost
// event target at that position. It tests overlays (topmost-first) before
// falling through to the main tree. Returns nil when no target is hit.
func (dl *DocumentLayout[S, C, Surf]) HitTest(x, y float32) event.EventTarget {
	if dl.cachedHitValid && dl.cachedHitX == x && dl.cachedHitY == y {
		return dl.cachedHitTarget
	}
	return dl.HitTestPoint(x, y).Target
}

// HitTestScrollbar resolves only the scrollbar portion of HitTestPoint at (x, y).
func (dl *DocumentLayout[S, C, Surf]) HitTestScrollbar(x, y float32) (ScrollbarHit, bool) {
	hit := dl.HitTestPoint(x, y)
	return hit.Scrollbar, hit.HasScrollbar
}

// hitEligible reports whether ro may be returned as a pointer hit target.
// Hidden and pointer-events: none boxes are skipped, but their descendants
// are still visited because they may override either property.
func hitEligible(ro render.Object) bool {
	ls := ro.LayoutStyle()

	return ls.Visibility == layout.VisibilityVisible &&
		ls.PointerEvents == layout.PointerEventsAuto
}

type hitContext struct {
	ptU           layout.Point
	pt            geom.Point
	scale         float32
	invScale      float32
	hasTransforms bool
	canPrune      func(render.Object) bool
	// modal is the topmost open modal element, nil when none is open.
	modal dom.Element
	// stack collects every eligible target in paint order instead of
	// stopping at the first, for ElementsFromPoint.
	stack *[]event.EventTarget
}

// inertObject reports whether ro is excluded from interaction and whether its
// whole subtree is. Unlike pointer-events: none, inert descendants can never
// opt back in.
func (h *hitContext) inertObject(ro render.Object) (skip, prune bool) {
	return objectInert(ro, h.modal != nil)
}

// objectInert checks the inert attribute on ro's element. The full ancestor
// and modal walk only runs while a modal is open, so the common path costs one
// attribute lookup.
func objectInert(ro render.Object, modalOpen bool) (skip, prune bool) {
	if ro == nil {
		return false, false
	}

	return nodeInert(ro.LogicalNode(), modalOpen)
}

// nodeInert is objectInert for a logical node.
func nodeInert(n dom.Node, modalOpen bool) (skip, prune bool) {
	if n == nil {
		return false, false
	}

	if el, ok := n.(dom.Element); ok && el.Inert() {
		return true, true
	}

	if !modalOpen {
		return false, false
	}

	return internaldom.InertState(n)
}

// hit records target and reports whether the walk may stop. A stacking walk
// keeps going so every element under the point is visited.
func (h *hitContext) hit(target event.EventTarget) (PointHit, bool) {
	if h.stack == nil {
		return PointHit{Target: target}, true
	}

	*h.stack = append(*h.stack, target)

	return PointHit{}, false
}

// HitTestPoint performs a single reverse-paint-order walk over overlays and
// the main fragment tree, returning both the topmost DOM EventTarget and any
// visible scrollbar hit at (x, y) in logical viewport coordinates.
func (dl *DocumentLayout[S, C, Surf]) HitTestPoint(x, y float32) PointHit {
	return dl.hitTestInto(x, y, nil)
}

// hitTestInto is HitTestPoint that, given a stack, appends every eligible
// target from topmost to bottommost instead of returning the first.
func (dl *DocumentLayout[S, C, Surf]) hitTestInto(
	x, y float32,
	stack *[]event.EventTarget,
) PointHit {
	dl.EnsureFreshLayout()
	p := dl.pipeline
	scale := p.QuantumScale
	dirty := p.View.HasDirty(paintFlags)
	hctx := hitContext{
		ptU:      layout.Pt(layout.Unit(x*scale), layout.Unit(y*scale)),
		pt:       geom.Point{X: x, Y: y},
		stack:    stack,
		scale:    scale,
		invScale: 1 / scale,
		hasTransforms: p.TransformOffset != nil &&
			(dirty || p.HasAnyTransform == nil || p.HasAnyTransform()),
		modal: internaldom.TopModal(p.Document),
	}
	if !dirty {
		hctx.canPrune = p.CanPruneSubtree
	}

	vpSize := dl.pipeline.View.ViewportSize()
	vpW, vpH := layout.Unit(vpSize.Width), layout.Unit(vpSize.Height)
	if vpW <= 0 || vpH <= 0 {
		if root := dl.pipeline.View.Fragment(); root != nil {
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
	overlays := dl.pipeline.View.Overlays()
	for _, ov := range slices.Backward(overlays) {
		hit, covered := dl.hitTestPointFragment(ov.Fragment(), ov.Offset(), activeClip, &hctx)
		if covered {
			return hit
		}
	}

	// Fall through to the main tree.
	rootOff := dl.rootOffset()
	hit, _ := dl.hitTestPointFragment(p.View.Fragment(), rootOff, activeClip, &hctx)
	return hit
}

// hitLeaf records the hit of a childless fragment when it is eligible and
// reports whether the walk may stop.
func (h *hitContext) hitLeaf(frag *layout.Fragment) (PointHit, bool) {
	ro, ok := frag.Node.(render.Object)
	if frag.IsLineBox || !ok || !hitEligible(ro) {
		return PointHit{}, false
	}
	if skip, _ := h.inertObject(ro); skip {
		return PointHit{}, false
	}

	return h.hit(ro.EventTarget())
}

func (dl *DocumentLayout[S, C, Surf]) hitTestPointFragment(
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

	selfInert := false
	if ro != nil && !frag.IsLineBox {
		skip, prune := hctx.inertObject(ro)
		if prune {
			return PointHit{}, false
		}
		selfInert = skip
	}

	if hctx.hasTransforms && ro != nil && !frag.IsLineBox {
		size := geom.Size{
			Width:  float32(frag.Size.Width) * hctx.invScale,
			Height: float32(frag.Size.Height) * hctx.invScale,
		}
		if tr := dl.pipeline.TransformOffset(ro, size); tr.X != 0 || tr.Y != 0 {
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
		if inBounds && ro != nil && !frag.IsLineBox && hitEligible(ro) {
			return hctx.hit(ro.EventTarget())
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

	var el dom.Element
	var sx, sy, maxX, maxY float32

	resolveOffsets := func() {
		if ro != nil {
			el, _ = ro.LogicalNode().(dom.Element)
		}
		port := &dl.pipeline.Port
		if port.ScrollOffset != nil {
			sx, sy, maxX, maxY = port.ScrollOffset(ro, el, frag)

			return
		}
		if el == nil || ls == nil {
			return
		}
		scrollable := ls.OverflowX.IsScrollable() || ls.OverflowY.IsScrollable()
		if !scrollable && !hasBar {
			return
		}

		rawX, rawY := el.Scroll()
		if rawX == 0 && rawY == 0 && (!hasBar || port.ScrollbarHitTest == nil) {
			return
		}
		mx, my := layout.MaxScroll(frag)
		maxX, maxY = float32(mx)*hctx.invScale, float32(my)*hctx.invScale
		if scrollable {
			sx = min(max(0, rawX), maxX)
			sy = min(max(0, rawY), maxY)
		}
	}

	hitScrollbar := func() (PointHit, bool) {
		port := &dl.pipeline.Port
		if hctx.stack != nil || port.ScrollbarHitTest == nil || el == nil ||
			!(hasBar || maxX > 0 || maxY > 0) || !hitEligible(ro) || selfInert {
			return PointHit{}, false
		}
		bounds := layout.Rect{Origin: origin, Size: frag.Size}
		if !activeClip.Overlaps(bounds) {
			return PointHit{}, false
		}

		query := ScrollbarQuery{
			Object:   ro,
			Element:  el,
			Fragment: frag,
			Bounds:   dl.logicalRect(bounds),
			Clip:     dl.logicalRect(activeClip),
			Point:    hctx.pt,
			Offset:   geom.Point{X: sx, Y: sy},
			Max:      geom.Point{X: maxX, Y: maxY},
		}
		sbHit, ok := port.ScrollbarHitTest(query)
		if !ok {
			return PointHit{}, false
		}

		return PointHit{
			Target:       ro.EventTarget(),
			Scrollbar:    sbHit,
			HasScrollbar: true,
		}, true
	}

	if clips || hasBar {
		resolveOffsets()
		if hit, ok := hitScrollbar(); ok {
			return hit, true
		}

		if clips {
			childClip = frag.ChildClip(ls, origin, activeClip)
			skipChildren = childClip.Size.Width <= 0 || childClip.Size.Height <= 0 ||
				!childClip.Contains(ptU)
		}
		if sx != 0 {
			childOrigin.X -= layout.Unit(math.Round(float64(sx * hctx.scale)))
		}
		if sy != 0 {
			childOrigin.Y -= layout.Unit(math.Round(float64(sy * hctx.scale)))
		}
	}

	hitChildren := func() (PointHit, bool) {
		for _, link := range slices.Backward(frag.Children) {
			cf := link.Fragment
			if cf == nil {
				continue
			}
			cx := childOrigin.X + link.Offset.X
			cy := childOrigin.Y + link.Offset.Y
			outside := ptU.X < cx || ptU.Y < cy ||
				ptU.X >= cx+cf.Size.Width || ptU.Y >= cy+cf.Size.Height
			if hctx.hasTransforms {
				cro, ok := cf.Node.(render.Object)
				if hctx.canPrune != nil && ok && hctx.canPrune(cro) && outside {
					continue
				}
			} else if outside {
				continue
			} else if len(cf.Children) == 0 {
				if hit, done := hctx.hitLeaf(cf); done {
					return hit, true
				}

				continue
			}
			hit, covered := dl.hitTestPointFragment(cf, layout.Pt(cx, cy), childClip, hctx)
			if covered {
				return hit, true
			}
		}

		return PointHit{}, false
	}

	if !skipChildren {
		if hit, ok := hitChildren(); ok {
			return hit, true
		}
	}

	if inBounds && ro != nil && !frag.IsLineBox && !selfInert && hitEligible(ro) {
		return hctx.hit(ro.EventTarget())
	}
	return PointHit{}, false
}
