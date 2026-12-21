package engine

import (
	"math"
	"slices"
	"sync"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

// ancestorPathCap sizes the stack buffer for the render ancestors of a query
// target; deeper trees fall back to the heap.
const ancestorPathCap = 16

// fragmentMatch is one fragment of a query target in viewport quanta.
type fragmentMatch struct {
	rect layout.Rect
	frag *layout.Fragment
}

// fragmentCollector walks the fragment tree toward one render object and
// gathers every fragment it owns, shifted by ancestor scroll and transforms.
// It is not generic so the walk stays free of type-parameter dictionaries.
type fragmentCollector struct {
	target    layout.Node
	path      []layout.Node
	pathBuf   [ancestorPathCap]layout.Node
	scale     float32
	invScale  float32
	transform func(render.Object, geom.Size) geom.Point

	// inlineFlow marks a display: inline element, which owns no fragment of
	// its own: its boxes are the runs its descendants place on line boxes.
	inlineFlow bool
	// textTarget collects the shaped runs of a text node.
	textTarget bool
	// keep records each match in matches in addition to the union.
	keep bool

	count   int
	union   layout.Rect
	matches []fragmentMatch
}

// collectorPool reuses collectors so single-box queries do not allocate.
var collectorPool = sync.Pool{
	New: func() any { return new(fragmentCollector) },
}

// releaseCollector clears c and returns it to the pool.
func releaseCollector(c *fragmentCollector) {
	*c = fragmentCollector{}
	collectorPool.Put(c)
}

// walk visits frag, whose parent origin (after ancestor shifts) is origin.
func (c *fragmentCollector) walk(frag *layout.Fragment, origin layout.Point) {
	if frag == nil {
		return
	}

	own := addPoints(origin, c.shift(frag))

	if frag.Node != nil && frag.Node == c.target {
		if !c.textTarget {
			c.add(layout.Rect{Origin: own, Size: frag.Size}, frag)

			return
		}

		if len(frag.Text) > 0 {
			c.add(layout.Rect{Origin: own, Size: frag.Size}, frag)

			return
		}
	} else if c.prunes(frag) {
		return
	}

	childOrigin, _ := frag.ChildViewportAtScale(own, layout.InfiniteRect(), c.scale)
	if frag.IsLineBox && c.inlineFlow {
		c.walkLine(frag, childOrigin)

		return
	}

	for _, link := range frag.Children {
		c.walk(link.Fragment, addPoints(childOrigin, link.Offset))
	}
}

// prunes reports whether frag lies off the path to the target.
func (c *fragmentCollector) prunes(frag *layout.Fragment) bool {
	if len(c.path) == 0 || frag.Node == nil || frag.Node.IsAnonymous() {
		return false
	}

	return !slices.Contains(c.path, frag.Node)
}

// walkLine adds the union of the runs on line that belong to an inline
// element, giving one box per line.
func (c *fragmentCollector) walkLine(line *layout.Fragment, origin layout.Point) {
	var union layout.Rect

	found := false

	for _, link := range line.Children {
		child := link.Fragment
		if child == nil || !c.ownsFragment(child.Node) {
			continue
		}

		offset := addPoints(addPoints(origin, link.Offset), c.shift(child))
		rect := layout.Rect{Origin: offset, Size: child.Size}

		if found {
			union = unionRects(union, rect)
		} else {
			union, found = rect, true
		}
	}

	if found {
		c.add(union, nil)
	}
}

// ownsFragment reports whether n is the target or one of its descendants.
func (c *fragmentCollector) ownsFragment(n layout.Node) bool {
	obj, ok := n.(render.Object)
	if !ok {
		return false
	}

	for cur := obj; cur != nil; cur = cur.Parent() {
		if layout.Node(cur) == c.target {
			return true
		}
	}

	return false
}

// shift returns the paint-time transform offset of frag in quanta.
func (c *fragmentCollector) shift(frag *layout.Fragment) layout.Point {
	if c.transform == nil || frag.IsLineBox {
		return layout.Point{}
	}

	obj, ok := frag.Node.(render.Object)
	if !ok {
		return layout.Point{}
	}

	size := geom.Size{
		Width:  float32(frag.Size.Width) * c.invScale,
		Height: float32(frag.Size.Height) * c.invScale,
	}

	offset := c.transform(obj, size)
	if offset.X == 0 && offset.Y == 0 {
		return layout.Point{}
	}

	return layout.Point{
		X: layout.Unit(math.Round(float64(offset.X * c.scale))),
		Y: layout.Unit(math.Round(float64(offset.Y * c.scale))),
	}
}

// add records one box of the target.
func (c *fragmentCollector) add(rect layout.Rect, frag *layout.Fragment) {
	if c.count == 0 {
		c.union = rect
	} else {
		c.union = unionRects(c.union, rect)
	}

	c.count++

	if c.keep {
		c.matches = append(c.matches, fragmentMatch{rect: rect, frag: frag})
	}
}

func addPoints(a, b layout.Point) layout.Point {
	return layout.Point{X: a.X + b.X, Y: a.Y + b.Y}
}

func unionRects(a, b layout.Rect) layout.Rect {
	left := min(a.Origin.X, b.Origin.X)
	top := min(a.Origin.Y, b.Origin.Y)
	right := max(a.Origin.X+a.Size.Width, b.Origin.X+b.Size.Width)
	bottom := max(a.Origin.Y+a.Size.Height, b.Origin.Y+b.Size.Height)

	return layout.Rect{
		Origin: layout.Point{X: left, Y: top},
		Size:   layout.Size{Width: right - left, Height: bottom - top},
	}
}

func unionGeomRects(a, b geom.Rect) geom.Rect {
	left := min(a.Origin.X, b.Origin.X)
	top := min(a.Origin.Y, b.Origin.Y)
	right := max(a.Origin.X+a.Size.Width, b.Origin.X+b.Size.Width)
	bottom := max(a.Origin.Y+a.Size.Height, b.Origin.Y+b.Size.Height)

	return geom.Rect{
		Origin: geom.Point{X: left, Y: top},
		Size:   geom.Size{Width: right - left, Height: bottom - top},
	}
}

// collect fills c with the boxes of n. It reports whether n has any.
func (dl *DocumentLayout[S, C, Surf]) collect(c *fragmentCollector, n dom.Node) bool {
	dl.EnsureFreshLayout()

	if n == nil {
		return false
	}

	ro := dl.pipeline.RenderObject(n)
	if ro == nil {
		return false
	}

	path := c.pathBuf[:0]
	for cur := ro; cur != nil; cur = cur.Parent() {
		path = append(path, cur)
	}

	p := dl.pipeline
	dirty := p.View.HasDirty(paintFlags)
	hasTransforms := p.TransformOffset != nil &&
		(dirty || p.HasAnyTransform == nil || p.HasAnyTransform())

	c.target = ro
	c.path = path
	c.scale = p.QuantumScale
	c.invScale = 1 / p.QuantumScale
	c.textTarget = n.Kind() == dom.KindText
	style := ro.LayoutStyle()
	c.inlineFlow = !c.textTarget && style != nil && style.Display == layout.DisplayInline

	if hasTransforms {
		c.transform = p.TransformOffset
	}

	for _, overlay := range p.View.Overlays() {
		c.walk(overlay.Fragment(), overlay.Offset())

		if c.count > 0 {
			return true
		}
	}

	c.walk(p.View.Fragment(), dl.rootOffset())

	return c.count > 0
}

// CollectElementBounds fills out with the post-transform viewport bounding
// rectangle of every rendered element in one top-down O(N) pass.
func (dl *DocumentLayout[S, C, Surf]) CollectElementBounds(out map[dom.Element]geom.Rect) {
	dl.EnsureFreshLayout()

	p := dl.pipeline
	dirty := p.View.HasDirty(paintFlags)
	hasTransforms := p.TransformOffset != nil &&
		(dirty || p.HasAnyTransform == nil || p.HasAnyTransform())

	var transform func(render.Object, geom.Size) geom.Point
	if hasTransforms {
		transform = p.TransformOffset
	}

	w := elementBoundsWalker{
		out:       out,
		scale:     p.QuantumScale,
		invScale:  1 / p.QuantumScale,
		transform: transform,
	}

	w.walk(p.View.Fragment(), dl.rootOffset())

	for _, overlay := range p.View.Overlays() {
		w.walk(overlay.Fragment(), overlay.Offset())
	}
}

type elementBoundsWalker struct {
	out       map[dom.Element]geom.Rect
	scale     float32
	invScale  float32
	transform func(render.Object, geom.Size) geom.Point
}

func (w *elementBoundsWalker) walk(frag *layout.Fragment, origin layout.Point) {
	if frag == nil {
		return
	}

	own := w.shiftedOrigin(frag, origin)
	w.recordFragment(frag, own)

	childOrigin, _ := frag.ChildViewportAtScale(own, layout.InfiniteRect(), w.scale)
	for _, link := range frag.Children {
		w.walk(link.Fragment, addPoints(childOrigin, link.Offset))
	}
}

func (w *elementBoundsWalker) shiftedOrigin(
	frag *layout.Fragment,
	origin layout.Point,
) layout.Point {
	if w.transform == nil || frag.Node == nil {
		return origin
	}

	ro, ok := frag.Node.(render.Object)
	if !ok {
		return origin
	}

	size := geom.Size{
		Width:  float32(frag.Size.Width) * w.invScale,
		Height: float32(frag.Size.Height) * w.invScale,
	}
	shift := w.transform(ro, size)
	if shift.X == 0 && shift.Y == 0 {
		return origin
	}

	return addPoints(origin, layout.Point{
		X: layout.Unit(shift.X * w.scale),
		Y: layout.Unit(shift.Y * w.scale),
	})
}

func (w *elementBoundsWalker) recordFragment(frag *layout.Fragment, own layout.Point) {
	if frag.Node == nil {
		return
	}

	ro, ok := frag.Node.(render.Object)
	if !ok {
		return
	}

	rect := geom.Rect{
		Origin: geom.Point{
			X: float32(own.X) * w.invScale,
			Y: float32(own.Y) * w.invScale,
		},
		Size: geom.Size{
			Width:  float32(frag.Size.Width) * w.invScale,
			Height: float32(frag.Size.Height) * w.invScale,
		},
	}

	if el, ok := ro.LogicalNode().(dom.Element); ok {
		w.record(el, rect)
	}

	if len(frag.Text) == 0 {
		return
	}

	for cur := ro.Parent(); cur != nil; cur = cur.Parent() {
		ls := cur.LayoutStyle()
		if ls == nil || ls.Display != layout.DisplayInline {
			break
		}
		if el, ok := cur.LogicalNode().(dom.Element); ok {
			w.record(el, rect)
		}
	}
}

func (w *elementBoundsWalker) record(el dom.Element, rect geom.Rect) {
	if prev, ok := w.out[el]; ok {
		w.out[el] = unionGeomRects(prev, rect)

		return
	}

	w.out[el] = rect
}

// BoundingClientRect returns the union of n's boxes in viewport coordinates
// after scroll and transforms.
func (dl *DocumentLayout[S, C, Surf]) BoundingClientRect(n dom.Node) (geom.Rect, bool) {
	c := collectorPool.Get().(*fragmentCollector)
	defer releaseCollector(c)

	if !dl.collect(c, n) {
		return geom.Rect{}, false
	}

	return dl.logicalRect(c.union), true
}

// ClientRects returns one rectangle per box of n, such as one per line of an
// inline element, or nil when n is not rendered.
func (dl *DocumentLayout[S, C, Surf]) ClientRects(n dom.Node) []geom.Rect {
	var buffer [4]fragmentMatch

	c := fragmentCollector{keep: true, matches: buffer[:0]}
	if !dl.collect(&c, n) {
		return nil
	}

	rects := make([]geom.Rect, len(c.matches))
	for i, match := range c.matches {
		rects[i] = dl.logicalRect(match.rect)
	}

	return rects
}

// ClientBox returns the border widths and the padding box size without
// reserved scrollbars.
func (dl *DocumentLayout[S, C, Surf]) ClientBox(
	el dom.Element,
) (top, left, width, height float32) {
	ro, frag := dl.renderedFragment(el)
	if frag == nil {
		return 0, 0, 0, 0
	}

	border := ro.LayoutStyle().BorderWidth
	bars := frag.ScrollbarSize()
	innerWidth := frag.Size.Width - border.Left - border.Right - bars.Width
	innerHeight := frag.Size.Height - border.Top - border.Bottom - bars.Height

	return dl.logical(border.Top),
		dl.logical(border.Left),
		max(0, dl.logical(innerWidth)),
		max(0, dl.logical(innerHeight))
}

// ScrollSize returns the padding box plus the distance it can scroll.
func (dl *DocumentLayout[S, C, Surf]) ScrollSize(el dom.Element) (width, height float32) {
	_, frag := dl.renderedFragment(el)
	if frag == nil {
		return 0, 0
	}

	_, _, clientWidth, clientHeight := dl.ClientBox(el)
	maxX, maxY := layout.MaxScroll(frag)

	return clientWidth + dl.logical(maxX), clientHeight + dl.logical(maxY)
}

// renderedFragment returns el's render object and fragment, or nils.
func (dl *DocumentLayout[S, C, Surf]) renderedFragment(
	el dom.Element,
) (render.Object, *layout.Fragment) {
	dl.EnsureFreshLayout()

	ro := dl.pipeline.RenderObject(el)
	if ro == nil || ro.LayoutStyle() == nil {
		return nil, nil
	}

	frag := ro.Fragment()
	if frag == nil {
		return nil, nil
	}

	return ro, frag
}

// ElementFromPoint returns the topmost hit-eligible public element at the
// viewport point.
func (dl *DocumentLayout[S, C, Surf]) ElementFromPoint(x, y float32) dom.Element {
	return publicElement(dl.HitTestPoint(x, y).Target)
}

// ElementsFromPoint returns every hit-eligible public element at the viewport
// point, topmost first, without duplicates.
func (dl *DocumentLayout[S, C, Surf]) ElementsFromPoint(x, y float32) []dom.Element {
	var buffer [8]event.EventTarget

	stack := buffer[:0]
	dl.hitTestInto(x, y, &stack)
	if len(stack) == 0 {
		return nil
	}

	elements := make([]dom.Element, 0, len(stack))

	for _, target := range stack {
		el := publicElement(target)
		if el == nil || slices.Contains(elements, el) {
			continue
		}

		elements = append(elements, el)
	}

	return elements
}

// publicElement maps a hit target to the element a program may see: a UA
// shadow node resolves to its host and a text node to its parent.
func publicElement(target event.EventTarget) dom.Element {
	node, ok := target.(dom.Node)
	if !ok {
		return nil
	}

	for cur := internaldom.Outer(node); cur != nil; cur = cur.Parent() {
		if el, ok := cur.(dom.Element); ok {
			return el
		}
	}

	return nil
}

// CaretPositionFromPoint resolves the nearest text position to the viewport
// point. A position inside a UA shadow subtree resolves to its public host.
func (dl *DocumentLayout[S, C, Surf]) CaretPositionFromPoint(
	x, y float32,
) (dom.CaretPosition, bool) {
	dl.EnsureFreshLayout()

	if !dl.inViewport(x, y) {
		return dom.CaretPosition{}, false
	}

	node, offset := dl.NodeAtPoint(x, y)
	if node == nil || internaldom.IsInert(node) {
		return dom.CaretPosition{}, false
	}

	if internaldom.IsUANode(node) {
		node, offset = internaldom.Outer(node), 0
	}

	position := dom.CaretPosition{OffsetNode: node, Offset: offset}
	position.Rect, position.HasRect = dl.caretRect(node, offset)

	return position, true
}

// inViewport reports whether the point lies in the viewport. Without a known
// viewport every point qualifies.
func (dl *DocumentLayout[S, C, Surf]) inViewport(x, y float32) bool {
	size := dl.ViewportSize()
	if size.Width <= 0 || size.Height <= 0 {
		return true
	}

	return x >= 0 && y >= 0 && x < size.Width && y < size.Height
}

// caretRect returns the zero-width caret rectangle at offset in n.
func (dl *DocumentLayout[S, C, Surf]) caretRect(n dom.Node, offset int) (geom.Rect, bool) {
	if n.Kind() == dom.KindText {
		return dl.textCaretRect(n, offset)
	}

	rect, ok := dl.BoundingClientRect(n)
	if !ok {
		return geom.Rect{}, false
	}

	rect.Size.Width = 0

	return rect, true
}

// textRuns collects the shaped runs of a text node in tree order.
func (dl *DocumentLayout[S, C, Surf]) textRuns(n dom.Node) []fragmentMatch {
	c := fragmentCollector{keep: true}
	if !dl.collect(&c, n) {
		return nil
	}

	return c.matches
}

// textCaretRect returns the caret rectangle at a rune offset of text n. An
// offset on a wrap boundary sits at the start of the next line.
func (dl *DocumentLayout[S, C, Surf]) textCaretRect(n dom.Node, offset int) (geom.Rect, bool) {
	runs := dl.textRuns(n)
	if len(runs) == 0 {
		return geom.Rect{}, false
	}

	consumed := 0

	for i, run := range runs {
		runes := runeCount(run.frag.Text)
		last := i == len(runs)-1

		if offset < consumed+runes || last {
			local := max(0, min(offset-consumed, runes))
			start, _ := runSpan(run.frag.Text, local, local)
			rect := layout.Rect{
				Origin: layout.Point{X: run.rect.Origin.X + start, Y: run.rect.Origin.Y},
				Size:   layout.Size{Height: run.rect.Size.Height},
			}

			return dl.logicalRect(rect), true
		}

		consumed += runes
	}

	return geom.Rect{}, false
}

// textRangeRects appends one rectangle per line for the runes [lo, hi) of
// text node n.
func (dl *DocumentLayout[S, C, Surf]) textRangeRects(
	rects []geom.Rect,
	n dom.Node,
	lo, hi int,
) []geom.Rect {
	consumed := 0

	for _, run := range dl.textRuns(n) {
		runes := runeCount(run.frag.Text)
		from := max(lo, consumed) - consumed
		to := min(hi, consumed+runes) - consumed
		consumed += runes

		if from >= to {
			continue
		}

		start, width := runSpan(run.frag.Text, from, to)
		rects = append(rects, dl.logicalRect(layout.Rect{
			Origin: layout.Point{X: run.rect.Origin.X + start, Y: run.rect.Origin.Y},
			Size:   layout.Size{Width: width, Height: run.rect.Size.Height},
		}))
	}

	return rects
}

func runeCount(clusters []layout.ShapedCluster) int {
	total := 0
	for _, cluster := range clusters {
		total += utf8.RuneCount(cluster.Bytes)
	}

	return total
}

// runSpan returns the advance before rune from and the advance of the runes
// [from, to) in clusters. A cluster counts when it overlaps the span.
func runSpan(clusters []layout.ShapedCluster, from, to int) (start, width layout.Unit) {
	seen := 0

	for _, cluster := range clusters {
		runes := utf8.RuneCount(cluster.Bytes)
		end := seen + runes

		switch {
		case end <= from:
			start += cluster.Advance
		case seen < to:
			width += cluster.Advance
		}

		seen = end
	}

	return start, width
}

// rangeWalk selects the rendered pieces of a range in tree order.
type rangeWalk[S any, C comparable, Surf comparable] struct {
	dl          *DocumentLayout[S, C, Surf]
	start, end  dom.Node
	startOffset int
	endOffset   int
	inside      bool
	finished    bool
	rects       []geom.Rect
}

// RangeClientRects returns one rectangle per selected text line and per fully
// selected leaf element. A collapsed or unrendered range returns nil.
func (dl *DocumentLayout[S, C, Surf]) RangeClientRects(r dom.Range) []geom.Rect {
	if r == nil || r.IsCollapsed() {
		return nil
	}

	start := r.StartContainer()
	if start == nil || !start.IsConnected() {
		return nil
	}

	dl.EnsureFreshLayout()

	walk := rangeWalk[S, C, Surf]{
		dl:          dl,
		start:       start,
		end:         r.EndContainer(),
		startOffset: r.StartOffset(),
		endOffset:   r.EndOffset(),
	}
	walk.visit(r.CommonAncestorContainer())

	return walk.rects
}

// RangeBoundingClientRect returns the union of the range rectangles, or the
// caret rectangle of a collapsed range.
func (dl *DocumentLayout[S, C, Surf]) RangeBoundingClientRect(r dom.Range) (geom.Rect, bool) {
	if r == nil {
		return geom.Rect{}, false
	}

	start := r.StartContainer()
	if start == nil || !start.IsConnected() {
		return geom.Rect{}, false
	}

	if r.IsCollapsed() {
		return dl.boundaryCaretRect(start, r.StartOffset())
	}

	rects := dl.RangeClientRects(r)
	if len(rects) == 0 {
		return geom.Rect{}, false
	}

	union := rects[0]
	for _, rect := range rects[1:] {
		union = unionGeomRects(union, rect)
	}

	return union, true
}

// boundaryCaretRect returns the caret rectangle of a range boundary point.
func (dl *DocumentLayout[S, C, Surf]) boundaryCaretRect(
	node dom.Node,
	offset int,
) (geom.Rect, bool) {
	if node.Kind() == dom.KindText {
		return dl.textCaretRect(node, offset)
	}

	var before, after dom.Node

	index := 0

	for child := range node.ChildNodes() {
		if index == offset {
			after = child

			break
		}

		before = child
		index++
	}

	switch {
	case after != nil:
		return dl.caretRect(after, 0)
	case before != nil:
		return dl.trailingCaretRect(before)
	default:
		return dl.caretRect(node, 0)
	}
}

// trailingCaretRect returns the caret rectangle after the content of n.
func (dl *DocumentLayout[S, C, Surf]) trailingCaretRect(n dom.Node) (geom.Rect, bool) {
	if text, ok := n.(dom.TextNode); ok {
		return dl.textCaretRect(n, utf8.RuneCountInString(text.Data()))
	}

	rect, ok := dl.BoundingClientRect(n)
	if !ok {
		return geom.Rect{}, false
	}

	rect.Origin.X += rect.Size.Width
	rect.Size.Width = 0

	return rect, true
}

// visit emits the rendered pieces of n that the range selects.
func (w *rangeWalk[S, C, Surf]) visit(n dom.Node) {
	if w.finished || n == nil {
		return
	}

	if n.Kind() == dom.KindText {
		w.visitText(n)

		return
	}

	if n.FirstChild() == nil {
		w.visitLeaf(n)

		return
	}

	index := 0

	for child := range n.ChildNodes() {
		if w.boundary(n, index); w.finished {
			return
		}

		w.visit(child)

		if w.finished {
			return
		}

		index++
	}

	w.boundary(n, index)
}

// boundary updates the walk at child index of container n.
func (w *rangeWalk[S, C, Surf]) boundary(n dom.Node, index int) {
	if n == w.end && index == w.endOffset {
		w.finished = true

		return
	}

	if n == w.start && index == w.startOffset {
		w.inside = true
	}
}

// visitText emits the selected runes of a text node.
func (w *rangeWalk[S, C, Surf]) visitText(n dom.Node) {
	text, ok := n.(dom.TextNode)
	if !ok {
		return
	}

	from, to := 0, utf8.RuneCountInString(text.Data())

	if n == w.start {
		from, w.inside = w.startOffset, true
	}

	if n == w.end {
		to, w.finished = w.endOffset, true
	}

	if !w.inside {
		return
	}

	w.rects = w.dl.textRangeRects(w.rects, n, from, to)
}

// visitLeaf emits the boxes of a childless element the range fully selects.
func (w *rangeWalk[S, C, Surf]) visitLeaf(n dom.Node) {
	if n == w.start || n == w.end || !w.inside {
		return
	}

	w.rects = append(w.rects, w.dl.ClientRects(n)...)
}

// ScrollIntoView scrolls each scrollable ancestor of el, innermost first, so
// el aligns with opts in that ancestor's scrollport.
func (dl *DocumentLayout[S, C, Surf]) ScrollIntoView(
	el dom.Element,
	opts dom.ScrollIntoViewOptions,
) {
	block := resolveScrollAlignment(opts.Block, dom.ScrollLogicalStart)
	inline := resolveScrollAlignment(opts.Inline, dom.ScrollLogicalNearest)

	for node := el.Parent(); node != nil; node = node.Parent() {
		ancestor, ok := node.(dom.Element)
		if !ok {
			continue
		}

		dl.alignInScroller(el, ancestor, block, inline)
	}
}

func resolveScrollAlignment(
	position, fallback dom.ScrollLogicalPosition,
) dom.ScrollLogicalPosition {
	if position == dom.ScrollLogicalAuto {
		return fallback
	}

	return position
}

// alignInScroller scrolls ancestor, when it scrolls, to align target.
func (dl *DocumentLayout[S, C, Surf]) alignInScroller(
	target, ancestor dom.Element,
	block, inline dom.ScrollLogicalPosition,
) {
	ro, frag := dl.renderedFragment(ancestor)
	if frag == nil {
		return
	}

	style := ro.LayoutStyle()
	maxX, maxY := dl.MaxScroll(ancestor)
	scrollX := style.OverflowX.IsScrollable() && maxX > 0
	scrollY := style.OverflowY.IsScrollable() && maxY > 0

	if !scrollX && !scrollY {
		return
	}

	targetRect, ok := dl.BoundingClientRect(target)
	if !ok {
		return
	}

	port, ok := dl.scrollport(ancestor)
	if !ok {
		return
	}

	currentX, currentY := ancestor.Scroll()
	nextX := min(max(0, currentX), maxX)
	nextY := min(max(0, currentY), maxY)

	if scrollX {
		nextX += scrollDelta(
			inline,
			targetRect.Origin.X,
			targetRect.Origin.X+targetRect.Size.Width,
			port.Origin.X,
			port.Origin.X+port.Size.Width,
		)
	}

	if scrollY {
		nextY += scrollDelta(
			block,
			targetRect.Origin.Y,
			targetRect.Origin.Y+targetRect.Size.Height,
			port.Origin.Y,
			port.Origin.Y+port.Size.Height,
		)
	}

	ancestor.ScrollTo(nextX, nextY)
}

// scrollport returns the padding box of el less its scrollbar gutters in
// viewport coordinates.
func (dl *DocumentLayout[S, C, Surf]) scrollport(el dom.Element) (geom.Rect, bool) {
	border, ok := dl.BoundingClientRect(el)
	if !ok {
		return geom.Rect{}, false
	}

	top, left, width, height := dl.ClientBox(el)

	return geom.Rect{
		Origin: geom.Point{X: border.Origin.X + left, Y: border.Origin.Y + top},
		Size:   geom.Size{Width: width, Height: height},
	}, true
}

// scrollDelta returns how far to scroll along one axis so the target edges
// [targetStart, targetEnd] align with the port edges per position.
func scrollDelta(
	position dom.ScrollLogicalPosition,
	targetStart, targetEnd, portStart, portEnd float32,
) float32 {
	switch position {
	case dom.ScrollLogicalStart:
		return targetStart - portStart
	case dom.ScrollLogicalEnd:
		return targetEnd - portEnd
	case dom.ScrollLogicalCenter:
		return (targetStart+targetEnd)/2 - (portStart+portEnd)/2
	default:
		return nearestScrollDelta(targetStart, targetEnd, portStart, portEnd)
	}
}

// nearestScrollDelta is the minimum scroll that reveals the target edges.
func nearestScrollDelta(targetStart, targetEnd, portStart, portEnd float32) float32 {
	startOutside := targetStart < portStart
	endOutside := targetEnd > portEnd
	larger := targetEnd-targetStart > portEnd-portStart

	switch {
	case !startOutside && !endOutside:
		return 0
	case startOutside && endOutside:
		return 0
	case startOutside && !larger, endOutside && larger:
		return targetStart - portStart
	default:
		return targetEnd - portEnd
	}
}
