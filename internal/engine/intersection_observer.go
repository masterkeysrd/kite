package engine

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/trace"
)

// notIntersectingIndex is the threshold index of a target outside the root.
// It differs from index 1 (touching the root at ratio 0) so crossing between
// the two always reports an entry.
const notIntersectingIndex = -1

// intersectionTarget is one observed element and the state last reported.
type intersectionTarget struct {
	element          dom.Element
	initialized      bool
	lastThreshold    int
	lastIntersecting bool
}

// intersectionSample is the measured intersection of one target.
type intersectionSample struct {
	bounding     geom.Rect
	intersection geom.Rect
	intersecting bool
	ratio        float32
}

// intersectionObserver implements dom.IntersectionObserver for one pipeline.
type intersectionObserver[S any, C comparable, Surf comparable] struct {
	pipeline   *Pipeline[S, C, Surf]
	callback   dom.IntersectionObserverCallback
	serial     uint64
	root       dom.Node
	margin     geom.Edges
	thresholds []float32
	targets    []*intersectionTarget
	queue      []dom.IntersectionObserverEntry
	registered bool
}

var _ dom.IntersectionObserver = (*intersectionObserver[struct{}, struct{}, int])(nil)

// NewIntersectionObserver creates an observer whose callback runs after layout
// and before paint of a frame of this pipeline's document. It returns
// dom.TypeError for an invalid root and dom.RangeError for a threshold outside
// [0, 1].
func (p *Pipeline[S, C, Surf]) NewIntersectionObserver(
	cb dom.IntersectionObserverCallback,
	options dom.IntersectionObserverInit,
) (dom.IntersectionObserver, error) {
	p.assertDocumentTask()

	if err := p.validateIntersectionRoot(options.Root); err != nil {
		return nil, err
	}

	thresholds, err := normalizeThresholds(options.Thresholds)
	if err != nil {
		return nil, err
	}

	p.intersectionSerial++

	return &intersectionObserver[S, C, Surf]{
		pipeline:   p,
		callback:   cb,
		serial:     p.intersectionSerial,
		root:       options.Root,
		margin:     options.RootMargin,
		thresholds: thresholds,
	}, nil
}

// Root returns the configured root, or nil for the document viewport.
func (o *intersectionObserver[S, C, Surf]) Root() dom.Node { return o.root }

// RootMargin returns the configured root margin.
func (o *intersectionObserver[S, C, Surf]) RootMargin() geom.Edges { return o.margin }

// Thresholds returns a copy of the sorted thresholds.
func (o *intersectionObserver[S, C, Surf]) Thresholds() []float32 {
	return slices.Clone(o.thresholds)
}

// Observe starts observing target.
func (o *intersectionObserver[S, C, Surf]) Observe(target dom.Element) {
	o.pipeline.assertDocumentTask()

	if !o.pipeline.observable(target) {
		return
	}

	for _, existing := range o.targets {
		if existing.element == target {
			return
		}
	}

	o.targets = append(o.targets, &intersectionTarget{element: target})
	o.pipeline.registerIntersectionObserver(o)
	o.pipeline.requestIntersectionFrame()
}

// Unobserve stops observing target.
func (o *intersectionObserver[S, C, Surf]) Unobserve(target dom.Element) {
	o.pipeline.assertDocumentTask()

	for i, existing := range o.targets {
		if existing.element != target {
			continue
		}

		o.targets = slices.Delete(o.targets, i, i+1)
		if len(o.targets) == 0 {
			o.pipeline.unregisterIntersectionObserver(o)
		}

		return
	}
}

// Disconnect stops observing every target and clears pending entries.
func (o *intersectionObserver[S, C, Surf]) Disconnect() {
	o.pipeline.assertDocumentTask()

	clear(o.targets)
	o.targets = o.targets[:0]
	o.queue = nil
	o.pipeline.unregisterIntersectionObserver(o)
}

// TakeRecords returns and clears the queued entries.
func (o *intersectionObserver[S, C, Surf]) TakeRecords() []dom.IntersectionObserverEntry {
	o.pipeline.assertDocumentTask()

	records := o.queue
	o.queue = nil

	return records
}

// validateIntersectionRoot accepts nil, this document or one of its elements.
func (p *Pipeline[S, C, Surf]) validateIntersectionRoot(root dom.Node) error {
	switch node := root.(type) {
	case nil:
		return nil
	case dom.Document:
		if node == p.Document {
			return nil
		}
	case dom.Element:
		if p.observable(node) {
			return nil
		}
	}

	return fmt.Errorf(
		"IntersectionObserver root must be nil, this Document or one of its Elements: %w",
		dom.TypeError,
	)
}

// normalizeThresholds validates thresholds and returns a sorted copy.
func normalizeThresholds(thresholds []float32) ([]float32, error) {
	if len(thresholds) == 0 {
		return []float32{0}, nil
	}

	sorted := slices.Clone(thresholds)
	for _, threshold := range sorted {
		if math.IsNaN(float64(threshold)) || threshold < 0 || threshold > 1 {
			return nil, fmt.Errorf(
				"IntersectionObserver threshold %v is outside [0, 1]: %w",
				threshold,
				dom.RangeError,
			)
		}
	}

	slices.Sort(sorted)

	return sorted, nil
}

// hasIntersectionObservers reports whether any observer has a target.
func (p *Pipeline[S, C, Surf]) hasIntersectionObservers() bool {
	return len(p.intersectionObservers) > 0
}

// registerIntersectionObserver adds o to the delivery list in creation order.
func (p *Pipeline[S, C, Surf]) registerIntersectionObserver(o *intersectionObserver[S, C, Surf]) {
	if o.registered {
		return
	}

	o.registered = true
	index, _ := slices.BinarySearchFunc(
		p.intersectionObservers,
		o.serial,
		func(existing *intersectionObserver[S, C, Surf], serial uint64) int {
			switch {
			case existing.serial < serial:
				return -1
			case existing.serial > serial:
				return 1
			}

			return 0
		},
	)
	p.intersectionObservers = slices.Insert(p.intersectionObservers, index, o)
}

// unregisterIntersectionObserver removes o from the delivery list.
func (p *Pipeline[S, C, Surf]) unregisterIntersectionObserver(o *intersectionObserver[S, C, Surf]) {
	if !o.registered {
		return
	}

	o.registered = false
	if index := slices.Index(p.intersectionObservers, o); index >= 0 {
		p.intersectionObservers = slices.Delete(p.intersectionObservers, index, index+1)
	}
}

// requestIntersectionFrame wakes an idle host so a new target gets its entry.
func (p *Pipeline[S, C, Surf]) requestIntersectionFrame() {
	if p.RequestFrame != nil {
		p.RequestFrame()
	}
}

// RestartClock makes the current host time the origin of entry timestamps.
func (p *Pipeline[S, C, Surf]) RestartClock() {
	p.start = p.Now()
}

// deliverIntersectionObservations evaluates every target against its root and
// delivers the queued entries in observer creation order.
func (p *Pipeline[S, C, Surf]) deliverIntersectionObservations(t *trace.Tracer) {
	if !p.hasIntersectionObservers() {
		return
	}

	elapsed := p.Now().Sub(p.start)
	p.intersectionScratch = append(p.intersectionScratch[:0], p.intersectionObservers...)
	observers := p.intersectionScratch

	defer func() {
		clear(p.intersectionScratch)
		p.intersectionScratch = p.intersectionScratch[:0]
	}()

	for _, observer := range observers {
		p.evaluateIntersections(observer, elapsed)
	}

	delivered := false

	for _, observer := range observers {
		if observer.callback == nil || len(observer.queue) == 0 {
			continue
		}

		entries := observer.queue
		observer.queue = nil
		delivered = true

		p.invokeIntersectionCallback(observer, entries)
	}

	if delivered {
		p.settleIntersectionCallbacks(t)
	}
}

// settleIntersectionCallbacks lays out changes a callback made so they paint
// in the same frame, and schedules another frame to re-evaluate the targets.
func (p *Pipeline[S, C, Surf]) settleIntersectionCallbacks(t *trace.Tracer) {
	needsSync, needsStyle := p.pendingDOMWork()
	const flags = render.DirtyStyle | render.ChildNeedsStyle |
		render.DirtyLayout | render.ChildNeedsLayout

	if !needsSync && !needsStyle && !p.View.HasDirty(flags) {
		return
	}

	p.layoutFrame(t)
	p.requestIntersectionFrame()
}

// invokeIntersectionCallback runs one observer callback in the host's scope.
func (p *Pipeline[S, C, Surf]) invokeIntersectionCallback(
	observer *intersectionObserver[S, C, Surf],
	entries []dom.IntersectionObserverEntry,
) {
	run := func() { observer.callback(entries, observer) }
	if p.InvokeCallback != nil {
		p.InvokeCallback(run)

		return
	}

	run()
}

// evaluateIntersections queues an entry for each target of o whose state
// changed since the last one.
func (p *Pipeline[S, C, Surf]) evaluateIntersections(
	o *intersectionObserver[S, C, Surf],
	elapsed time.Duration,
) {
	rootBounds, hasRoot := p.intersectionRootBounds(o)

	for _, target := range o.targets {
		sample := p.sampleIntersection(o, target.element, rootBounds, hasRoot)
		index := thresholdIndex(o.thresholds, sample)

		unchanged := target.initialized &&
			index == target.lastThreshold &&
			sample.intersecting == target.lastIntersecting
		if unchanged {
			continue
		}

		target.initialized = true
		target.lastThreshold = index
		target.lastIntersecting = sample.intersecting

		entry := dom.IntersectionObserverEntry{
			Time:               elapsed,
			HasRootBounds:      hasRoot,
			BoundingClientRect: sample.bounding,
			IntersectionRect:   sample.intersection,
			IsIntersecting:     sample.intersecting,
			IntersectionRatio:  sample.ratio,
			Target:             target.element,
		}
		if hasRoot {
			entry.RootBounds = rootBounds
		}

		o.queue = append(o.queue, entry)
	}
}

// intersectionRootBounds resolves the root rectangle in viewport coordinates,
// grown by the root margin. It reports false for an unrendered root element.
func (p *Pipeline[S, C, Surf]) intersectionRootBounds(
	o *intersectionObserver[S, C, Surf],
) (geom.Rect, bool) {
	rootElement, isElement := o.root.(dom.Element)
	if !isElement {
		viewport := geom.Rect{Size: p.layout.ViewportSize()}

		return applyRootMargin(viewport, o.margin), true
	}

	scrollport, ok := p.scrollportRect(rootElement)
	if !ok {
		return geom.Rect{}, false
	}

	return applyRootMargin(scrollport, o.margin), true
}

// applyRootMargin grows rect by margin, never below zero size.
func applyRootMargin(rect geom.Rect, margin geom.Edges) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{X: rect.Origin.X - margin.Left, Y: rect.Origin.Y - margin.Top},
		Size: geom.Size{
			Width:  max(0, rect.Size.Width+margin.Left+margin.Right),
			Height: max(0, rect.Size.Height+margin.Top+margin.Bottom),
		},
	}
}

// scrollportRect returns the padding box of el without scrollbar gutters, in
// viewport coordinates. It reports false when el is not rendered.
func (p *Pipeline[S, C, Surf]) scrollportRect(el dom.Element) (geom.Rect, bool) {
	if !el.IsConnected() || !p.layout.IsRendered(el) {
		return geom.Rect{}, false
	}

	ro := p.RenderObject(el)
	if ro == nil {
		return geom.Rect{}, false
	}

	frag := ro.Fragment()
	style := ro.LayoutStyle()
	if frag == nil || style == nil {
		return geom.Rect{}, false
	}

	border, _, ok := p.layout.ScrolledBounds(el)
	if !ok {
		return geom.Rect{}, false
	}

	width, bars := style.BorderWidth, frag.ScrollbarSize()
	padding := layout.Rect{
		Origin: layout.Point{X: border.Origin.X + width.Left, Y: border.Origin.Y + width.Top},
		Size: layout.Size{
			Width:  max(0, border.Size.Width-width.Left-width.Right-bars.Width),
			Height: max(0, border.Size.Height-width.Top-width.Bottom-bars.Height),
		},
	}

	return p.layout.logicalRect(padding), true
}

// sampleIntersection measures target against rootBounds.
func (p *Pipeline[S, C, Surf]) sampleIntersection(
	o *intersectionObserver[S, C, Surf],
	target dom.Element,
	rootBounds geom.Rect,
	hasRoot bool,
) intersectionSample {
	if !hasRoot || !target.IsConnected() || !p.layout.IsRendered(target) {
		return intersectionSample{}
	}

	bounding, ok := p.layout.BoundingClientRect(target)
	if !ok {
		return intersectionSample{}
	}

	sample := intersectionSample{bounding: bounding}

	visible, ok := p.clipToAncestors(target, o.root, bounding)
	if !ok {
		return sample
	}

	visible, ok = intersectRects(visible, rootBounds)
	if !ok {
		return sample
	}

	sample.intersection = visible
	sample.intersecting = true
	sample.ratio = intersectionRatio(bounding, visible)

	return sample
}

// clipToAncestors clips rect by every clipping ancestor of target below root.
// It reports false when nothing remains or an element root is not an ancestor.
func (p *Pipeline[S, C, Surf]) clipToAncestors(
	target dom.Element,
	root dom.Node,
	rect geom.Rect,
) (geom.Rect, bool) {
	_, needsRoot := root.(dom.Element)
	reachedRoot := false

	for node := target.Parent(); node != nil; node = node.Parent() {
		if needsRoot && node == root {
			reachedRoot = true

			break
		}

		ancestor, ok := node.(dom.Element)
		if !ok {
			continue
		}

		clipped, ok := p.clipToAncestor(ancestor, rect)
		if !ok {
			return geom.Rect{}, false
		}

		rect = clipped
	}

	if needsRoot && !reachedRoot {
		return geom.Rect{}, false
	}

	return rect, true
}

// clipToAncestor clips rect to the scrollport of ancestor along each axis the
// ancestor clips. It reports false when nothing remains.
func (p *Pipeline[S, C, Surf]) clipToAncestor(
	ancestor dom.Element,
	rect geom.Rect,
) (geom.Rect, bool) {
	ro := p.RenderObject(ancestor)
	if ro == nil {
		return rect, true
	}

	style := ro.LayoutStyle()
	if style == nil {
		return rect, true
	}

	clipX := style.OverflowX != layout.OverflowVisible
	clipY := style.OverflowY != layout.OverflowVisible
	if !clipX && !clipY {
		return rect, true
	}

	scrollport, ok := p.scrollportRect(ancestor)
	if !ok {
		return rect, true
	}

	if clipX {
		rect.Origin.X, rect.Size.Width, ok = intersectSpan(
			rect.Origin.X, rect.Size.Width,
			scrollport.Origin.X, scrollport.Size.Width,
		)
		if !ok {
			return geom.Rect{}, false
		}
	}

	if clipY {
		rect.Origin.Y, rect.Size.Height, ok = intersectSpan(
			rect.Origin.Y, rect.Size.Height,
			scrollport.Origin.Y, scrollport.Size.Height,
		)
		if !ok {
			return geom.Rect{}, false
		}
	}

	return rect, true
}

// intersectSpan intersects two spans. Touching spans intersect with length 0.
func intersectSpan(start, length, otherStart, otherLength float32) (float32, float32, bool) {
	from := max(start, otherStart)
	to := min(start+length, otherStart+otherLength)
	if to < from {
		return 0, 0, false
	}

	return from, to - from, true
}

// intersectRects intersects two rectangles. Touching edges intersect with a
// zero extent, which keeps zero-area targets inside the root intersecting.
func intersectRects(a, b geom.Rect) (geom.Rect, bool) {
	x, width, ok := intersectSpan(a.Origin.X, a.Size.Width, b.Origin.X, b.Size.Width)
	if !ok {
		return geom.Rect{}, false
	}

	y, height, ok := intersectSpan(a.Origin.Y, a.Size.Height, b.Origin.Y, b.Size.Height)
	if !ok {
		return geom.Rect{}, false
	}

	return geom.Rect{
		Origin: geom.Point{X: x, Y: y},
		Size:   geom.Size{Width: width, Height: height},
	}, true
}

// intersectionRatio returns the visible fraction of target. A zero-area target
// that intersects counts as fully visible.
func intersectionRatio(target, visible geom.Rect) float32 {
	targetArea := target.Size.Width * target.Size.Height
	if targetArea <= 0 {
		return 1
	}

	visibleArea := visible.Size.Width * visible.Size.Height

	return min(1, max(0, visibleArea/targetArea))
}

// thresholdIndex counts the thresholds the sample reached, or
// notIntersectingIndex outside the root.
func thresholdIndex(thresholds []float32, sample intersectionSample) int {
	if !sample.intersecting {
		return notIntersectingIndex
	}

	reached := 0
	for _, threshold := range thresholds {
		if threshold > sample.ratio {
			break
		}

		reached++
	}

	return reached
}
