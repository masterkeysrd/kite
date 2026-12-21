package engine

import (
	"math"
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/trace"
)

// resizeLoopErrorMessage is reported when the shallowest-depth guard leaves
// notifications for the next frame.
const resizeLoopErrorMessage = "ResizeObserver loop completed with undelivered notifications"

// resizeObservation is one observed target and the size last delivered for it.
type resizeObservation struct {
	target   dom.Element
	box      dom.ResizeObserverBox
	reported bool
	last     dom.ResizeObserverSize
}

// activeResize is a changed observation with the entry that will report it.
type activeResize struct {
	observation *resizeObservation
	size        dom.ResizeObserverSize
	entry       dom.ResizeObserverEntry
	depth       int
}

// resizeObserver implements dom.ResizeObserver for one pipeline.
type resizeObserver[S any, C comparable, Surf comparable] struct {
	pipeline     *Pipeline[S, C, Surf]
	callback     dom.ResizeObserverCallback
	serial       uint64
	observations []*resizeObservation
	registered   bool
	active       []activeResize
}

var _ dom.ResizeObserver = (*resizeObserver[struct{}, struct{}, int])(nil)

// NewResizeObserver creates an observer whose callback runs after layout and
// before paint of a frame of this pipeline's document.
func (p *Pipeline[S, C, Surf]) NewResizeObserver(
	cb dom.ResizeObserverCallback,
) dom.ResizeObserver {
	p.assertDocumentTask()
	p.resizeSerial++

	return &resizeObserver[S, C, Surf]{
		pipeline: p,
		callback: cb,
		serial:   p.resizeSerial,
	}
}

// Observe starts observing target, or replaces its options.
func (o *resizeObserver[S, C, Surf]) Observe(
	target dom.Element,
	options dom.ResizeObserverOptions,
) {
	o.pipeline.assertDocumentTask()

	if !o.pipeline.observable(target) {
		return
	}

	for _, existing := range o.observations {
		if existing.target == target {
			existing.box = options.Box
			existing.reported = false

			o.pipeline.requestResizeFrame()

			return
		}
	}

	o.observations = append(o.observations, &resizeObservation{target: target, box: options.Box})
	o.pipeline.registerResizeObserver(o)
	o.pipeline.requestResizeFrame()
}

// Unobserve stops observing target.
func (o *resizeObserver[S, C, Surf]) Unobserve(target dom.Element) {
	o.pipeline.assertDocumentTask()

	for i, existing := range o.observations {
		if existing.target != target {
			continue
		}

		o.observations = slices.Delete(o.observations, i, i+1)
		if len(o.observations) == 0 {
			o.pipeline.unregisterResizeObserver(o)
		}

		return
	}
}

// Disconnect stops observing every target.
func (o *resizeObserver[S, C, Surf]) Disconnect() {
	o.pipeline.assertDocumentTask()

	clear(o.observations)
	o.observations = o.observations[:0]
	o.pipeline.unregisterResizeObserver(o)
}

// assertDocumentTask rejects use outside the document's task scope.
func (p *Pipeline[S, C, Surf]) assertDocumentTask() {
	if checkTasks {
		p.Document.Body()
	}
}

// observable reports whether target is a public element of this document.
func (p *Pipeline[S, C, Surf]) observable(target dom.Element) bool {
	if target == nil || internaldom.IsUANode(target) {
		return false
	}

	return target.OwnerDocument() == p.Document
}

// hasResizeObservers reports whether any observer has a target.
func (p *Pipeline[S, C, Surf]) hasResizeObservers() bool {
	return len(p.resizeObservers) > 0
}

// registerResizeObserver adds o to the delivery list in creation order.
func (p *Pipeline[S, C, Surf]) registerResizeObserver(o *resizeObserver[S, C, Surf]) {
	if o.registered {
		return
	}

	o.registered = true
	index, _ := slices.BinarySearchFunc(
		p.resizeObservers,
		o.serial,
		func(existing *resizeObserver[S, C, Surf], serial uint64) int {
			switch {
			case existing.serial < serial:
				return -1
			case existing.serial > serial:
				return 1
			}

			return 0
		},
	)
	p.resizeObservers = slices.Insert(p.resizeObservers, index, o)
}

// unregisterResizeObserver removes o from the delivery list.
func (p *Pipeline[S, C, Surf]) unregisterResizeObserver(o *resizeObserver[S, C, Surf]) {
	if !o.registered {
		return
	}

	o.registered = false
	if index := slices.Index(p.resizeObservers, o); index >= 0 {
		p.resizeObservers = slices.Delete(p.resizeObservers, index, index+1)
	}
}

// requestResizeFrame wakes an idle host so a new target gets its first entry.
func (p *Pipeline[S, C, Surf]) requestResizeFrame() {
	if p.RequestFrame != nil {
		p.RequestFrame()
	}
}

// layoutFrame runs Sync, Style and Layout with the pipeline marked active.
func (p *Pipeline[S, C, Surf]) layoutFrame(t *trace.Tracer) {
	p.active = true
	t.Record("Phase:Sync", p.Sync)
	t.Record("Phase:Style", p.Style)
	t.Record("Phase:Layout", func() { p.Layout(t) })
	p.active = false
}

// deliverResizeObservations runs the active observation loop of Resize
// Observer Level 1 section 4.2. Each round re-lays out the document, so an
// observer's changes are painted in the same frame.
func (p *Pipeline[S, C, Surf]) deliverResizeObservations(t *trace.Tracer) {
	depth := 0
	skipped := false

	for {
		var anyActive bool

		anyActive, skipped = p.gatherResizeObservations(depth)
		if !anyActive {
			break
		}

		depth = p.broadcastResizeObservations()
		p.layoutFrame(t)
	}

	if !skipped {
		return
	}

	if p.OnResizeLoopError != nil {
		p.OnResizeLoopError(resizeLoopErrorMessage)
	}

	p.requestResizeFrame()
}

// gatherResizeObservations collects the observations deeper than depth whose
// observed box changed. It reports whether any exist and whether a changed
// target at or above depth was left out.
func (p *Pipeline[S, C, Surf]) gatherResizeObservations(depth int) (found, skipped bool) {
	for _, observer := range p.resizeObservers {
		observer.active = observer.active[:0]

		for _, observation := range observer.observations {
			sample, ok := p.sampleResize(observation.target)
			if !ok {
				continue
			}

			size := sample.sizeOf(observation.box)
			if observation.reported && observation.last == size {
				continue
			}

			targetDepth := nodeDepth(observation.target)
			if targetDepth <= depth {
				skipped = true

				continue
			}

			found = true
			observer.active = append(observer.active, activeResize{
				observation: observation,
				size:        size,
				entry:       sample.entry(observation.target),
				depth:       targetDepth,
			})
		}
	}

	return found, skipped
}

// broadcastResizeObservations delivers the gathered entries in observer
// creation order and returns the shallowest depth among delivered targets.
func (p *Pipeline[S, C, Surf]) broadcastResizeObservations() int {
	p.resizeScratch = append(p.resizeScratch[:0], p.resizeObservers...)
	observers := p.resizeScratch

	defer func() {
		clear(p.resizeScratch)
		p.resizeScratch = p.resizeScratch[:0]
	}()

	shallowest := math.MaxInt

	for _, observer := range observers {
		if len(observer.active) == 0 {
			continue
		}

		entries := make([]dom.ResizeObserverEntry, 0, len(observer.active))
		for _, active := range observer.active {
			active.observation.reported = true
			active.observation.last = active.size
			shallowest = min(shallowest, active.depth)
			entries = append(entries, active.entry)
		}

		observer.active = observer.active[:0]
		p.invokeResizeCallback(observer, entries)
	}

	return shallowest
}

// invokeResizeCallback runs one observer callback in the host's callback scope.
func (p *Pipeline[S, C, Surf]) invokeResizeCallback(
	observer *resizeObserver[S, C, Surf],
	entries []dom.ResizeObserverEntry,
) {
	if observer.callback == nil {
		return
	}

	run := func() { observer.callback(entries, observer) }
	if p.InvokeCallback != nil {
		p.InvokeCallback(run)

		return
	}

	run()
}

// resizeSample holds the box sizes of one target in logical units.
type resizeSample struct {
	border         dom.ResizeObserverSize
	content        dom.ResizeObserverSize
	devicePixel    dom.ResizeObserverSize
	paddingOffsetX float32
	paddingOffsetY float32
}

// sizeOf returns the size of the selected box.
func (s resizeSample) sizeOf(box dom.ResizeObserverBox) dom.ResizeObserverSize {
	switch box {
	case dom.ResizeObserverBorderBox:
		return s.border
	case dom.ResizeObserverDevicePixelContentBox:
		return s.devicePixel
	}

	return s.content
}

// entry builds the public entry for target using one shared backing array for
// its three single-element box size slices.
func (s resizeSample) entry(target dom.Element) dom.ResizeObserverEntry {
	boxes := [3]dom.ResizeObserverSize{s.border, s.content, s.devicePixel}

	return dom.ResizeObserverEntry{
		Target: target,
		ContentRect: geom.Rect{
			Origin: geom.Point{X: s.paddingOffsetX, Y: s.paddingOffsetY},
			Size:   geom.Size{Width: s.content.InlineSize, Height: s.content.BlockSize},
		},
		BorderBoxSize:             boxes[0:1:1],
		ContentBoxSize:            boxes[1:2:2],
		DevicePixelContentBoxSize: boxes[2:3:3],
	}
}

// sampleResize measures target after layout. It reports false for a target
// that is not connected. A connected target without a fragment measures 0x0.
func (p *Pipeline[S, C, Surf]) sampleResize(target dom.Element) (resizeSample, bool) {
	if !target.IsConnected() {
		return resizeSample{}, false
	}

	ro := p.RenderObject(target)
	if ro == nil {
		return resizeSample{}, true
	}

	frag := ro.Fragment()
	style := ro.LayoutStyle()
	if frag == nil || style == nil || style.Display == layout.DisplayNone {
		return resizeSample{}, true
	}

	scrollbar := frag.ScrollbarSize()
	insetX := style.BorderWidth.Left + style.BorderWidth.Right +
		style.Padding.Left + style.Padding.Right + scrollbar.Width
	insetY := style.BorderWidth.Top + style.BorderWidth.Bottom +
		style.Padding.Top + style.Padding.Bottom + scrollbar.Height

	scale := p.QuantumScale
	borderW := float32(frag.Size.Width) / scale
	borderH := float32(frag.Size.Height) / scale
	contentW := max(0, float32(frag.Size.Width-insetX)/scale)
	contentH := max(0, float32(frag.Size.Height-insetY)/scale)
	ratio := p.resizeDevicePixelRatio()

	return resizeSample{
		border:  dom.ResizeObserverSize{InlineSize: borderW, BlockSize: borderH},
		content: dom.ResizeObserverSize{InlineSize: contentW, BlockSize: contentH},
		devicePixel: dom.ResizeObserverSize{
			InlineSize: float32(math.Round(float64(contentW * ratio))),
			BlockSize:  float32(math.Round(float64(contentH * ratio))),
		},
		paddingOffsetX: float32(style.Padding.Left) / scale,
		paddingOffsetY: float32(style.Padding.Top) / scale,
	}, true
}

// resizeDevicePixelRatio returns the port's ratio, at least 1.
func (p *Pipeline[S, C, Surf]) resizeDevicePixelRatio() float32 {
	if p.DevicePixelRatio == nil {
		return 1
	}

	return max(1, p.DevicePixelRatio())
}

// nodeDepth counts the ancestors of n.
func nodeDepth(n dom.Node) int {
	depth := 0
	for parent := n.Parent(); parent != nil; parent = parent.Parent() {
		depth++
	}

	return depth
}
