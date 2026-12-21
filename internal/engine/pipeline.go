package engine

import (
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/trace"
)

// Painter records a laid-out tree into a surface.
type Painter[Surf any] interface {
	Paint(layout *render.RenderView, s Surf)
}

// Target lends a surface for one frame. A zero surface defers the frame.
type Target[Surf any] interface {
	BeginFrame() Surf
	EndFrame() error
}

const paintFlags = render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint

// Port supplies the layout, painting and input strategies for one document.
type Port[S any, C comparable, Surf comparable] struct {
	Resolver *styler.Resolver[S, C]
	Context  *layout.Context
	Painter  Painter[Surf]
	Target   Target[Surf]

	QuantumScale     float32
	TextHitTester    layout.TextHitTester
	RootOffset       func() layout.Point
	TransformOffset  func(render.Object, geom.Size) geom.Point
	HasAnyTransform  func() bool
	CanPruneSubtree  func(render.Object) bool
	ScrollOffset     func(render.Object, dom.Element, *layout.Fragment) (x, y, maxX, maxY float32)
	ScrollbarHitTest func(ScrollbarQuery) (ScrollbarHit, bool)

	// DevicePixelRatio reports device pixels per logical unit. Nil means 1.
	DevicePixelRatio func() float32
	// InvokeCallback runs an observer callback in the host's task and
	// microtask scope. Nil runs it directly.
	InvokeCallback func(fn func())
	// RequestFrame wakes an idle host when a resize target is added.
	RequestFrame func()
	// OnResizeLoopError receives the diagnostic when the resize loop leaves
	// notifications for the next frame.
	OnResizeLoopError func(msg string)
	// Now reports the host clock that stamps intersection entries. Nil
	// means time.Now.
	Now func() time.Time
}

// Pipeline owns the render tree and runs the five stages for one document.
// Surf is comparable so the zero surface from BeginFrame is detected with ==.
type Pipeline[S any, C comparable, Surf comparable] struct {
	Port[S, C, Surf]
	Document dom.Document
	View     *render.RenderView
	Focus    *focus.Manager
	Tracer   atomic.Pointer[trace.Tracer]
	layout   DocumentLayout[S, C, Surf]
	version  uint64
	active   bool
	deferred bool
	treeState
	styleStack      []render.Object
	resizeObservers []*resizeObserver[S, C, Surf]
	resizeScratch   []*resizeObserver[S, C, Surf]
	resizeSerial    uint64

	start                 time.Time
	intersectionObservers []*intersectionObserver[S, C, Surf]
	intersectionScratch   []*intersectionObserver[S, C, Surf]
	intersectionSerial    uint64
}

var _ FrameRunner = (*Pipeline[struct{}, struct{}, any])(nil)

// NewPipeline binds the document and its layout queries to the render tree.
func NewPipeline[S any, C comparable, Surf comparable](
	doc dom.Document,
	tree *render.RenderView,
	manager *focus.Manager,
	port Port[S, C, Surf],
) *Pipeline[S, C, Surf] {
	if port.QuantumScale <= 0 {
		port.QuantumScale = 1
	}
	if port.Now == nil {
		port.Now = time.Now
	}
	p := &Pipeline[S, C, Surf]{Document: doc, View: tree, Focus: manager, Port: port}
	p.start = port.Now()
	p.layout.pipeline = p
	if p.Context != nil {
		p.Context.Styles = &p.layout
	}
	tree.SetLogicalNode(doc)
	p.SetRenderObject(doc, tree)
	return p
}

// DocumentLayout returns the persistent geometry and hit-test provider.
func (p *Pipeline[S, C, Surf]) DocumentLayout() *DocumentLayout[S, C, Surf] {
	return &p.layout
}

// LayoutVersion identifies the last committed frame.
func (p *Pipeline[S, C, Surf]) LayoutVersion() uint64 { return p.version }

// Render updates the tree, records a frame when possible and returns the commit error.
func (p *Pipeline[S, C, Surf]) Render(t *trace.Tracer) error {
	p.layoutFrame(t)
	if p.hasResizeObservers() {
		p.deliverResizeObservations(t)
	}
	p.deliverIntersectionObservations(t)
	t.Record("Phase:Paint", p.Paint)
	if p.deferred {
		return nil
	}
	var err error
	t.Record("Phase:Commit", func() { err = p.Commit() })
	return err
}

// Paint acquires a surface and records the document and overlays into it.
func (p *Pipeline[S, C, Surf]) Paint() {
	if checkTasks {
		defer internaldom.EnterPhase(p.Document, internaldom.Paint)()
	}
	s := p.Target.BeginFrame()
	var zero Surf
	p.deferred = s == zero
	if p.deferred {
		return
	}
	p.Painter.Paint(p.View, s)
	p.View.ClearDirtyRecursive(paintFlags)
	for _, overlay := range p.View.Overlays() {
		overlay.ClearDirtyRecursive(paintFlags)
	}
}

// Commit hands the recorded frame to the target.
func (p *Pipeline[S, C, Surf]) Commit() error {
	if err := p.Target.EndFrame(); err != nil {
		return err
	}
	p.version++
	return nil
}

// Deferred reports whether the last frame is waiting for a surface.
func (p *Pipeline[S, C, Surf]) Deferred() bool { return p.deferred }

// Sync projects structural changes into the render tree and reconciles focus.
func (p *Pipeline[S, C, Surf]) Sync() {
	p.projectTree()

	// Focus reconciliation dispatches author listeners. Run them in the
	// surrounding task, after projection has stopped walking the tree.
	focused := p.Document.ActiveElement()
	if p.Document.IsElementFocused(focused) && !focused.IsConnected() {
		p.Focus.Blur()
	}
	p.Focus.SetInitialFocus()
}

func (p *Pipeline[S, C, Surf]) projectTree() {
	if checkTasks {
		defer internaldom.EnterPhase(p.Document, internaldom.Sync)()
	}
	dn := internaldom.AsDirty(p.Document)
	if dn.NeedsSync() || dn.ChildNeedsSync() {
		p.syncRenderTree(p.Document, p.View)
		p.syncOverlays(p.Document)
	} else if ol, ok := p.Document.(overlayList); ok {
		for i := range ol.NumOverlays() {
			od := internaldom.AsDirty(ol.OverlayAt(i))
			if od.NeedsSync() || od.ChildNeedsSync() {
				p.syncOverlays(p.Document)
				break
			}
		}
	} else if hasOverlays(p.Document) {
		p.syncDirtyOverlaysSlow(p.Document)
	}
}

func (p *Pipeline[S, C, Surf]) propagateStyleDirty(root render.Object) {
	if root == nil {
		return
	}

	p.styleStack = append(p.styleStack[:0], root)

	for len(p.styleStack) > 0 {
		idx := len(p.styleStack) - 1
		ro := p.styleStack[idx]
		p.styleStack[idx] = nil
		p.styleStack = p.styleStack[:idx]

		n := ro.LogicalNode()
		skipChildren := false

		if n != nil {
			if de := internaldom.AsDirtyElement(n); de != nil {
				if de.IsDirtyStyle() {
					ro.MarkDirty(render.DirtyStyle)
					de.ClearDirtyStyle()
				}
				skipChildren = !de.HasDirtyStyleChild()
				de.ClearStyleFlags()
			} else if dn := internaldom.AsDirty(n); dn != nil {
				skipChildren = !dn.HasDirtyStyleChild()
				dn.ClearStyleFlags()
			}
		}

		if !skipChildren {
			for child := ro.FirstChild(); child != nil; child = child.NextSibling() {
				p.styleStack = append(p.styleStack, child)
			}
		}
	}
}

// Style resolves dirty styles for the document and overlays.
func (p *Pipeline[S, C, Surf]) Style() {
	if checkTasks {
		defer internaldom.EnterPhase(p.Document, internaldom.Style)()
	}
	p.propagateStyleDirty(p.View)
	for _, overlay := range p.View.Overlays() {
		p.propagateStyleDirty(overlay)
	}

	p.Resolver.ResolveTree(p.View, nil, false)

	for _, overlay := range p.View.Overlays() {
		p.Resolver.ResolveTree(overlay, nil, false)
	}

	dn := internaldom.AsDirty(p.Document)
	dn.ClearStyleFlags()
	if ol, ok := p.Document.(overlayList); ok {
		for i := range ol.NumOverlays() {
			if de := internaldom.AsDirtyElement(ol.OverlayAt(i)); de != nil {
				de.ClearDirtyStyle()
				de.ClearStyleFlags()
			}
		}
	} else if hasOverlays(p.Document) {
		clearOverlayStyleFlagsSlow(p.Document)
	}
}

// Layout updates dirty fragments and reports whether layout ran.
func (p *Pipeline[S, C, Surf]) Layout(tracer *trace.Tracer) bool {
	if checkTasks {
		defer internaldom.EnterPhase(p.Document, internaldom.Layout)()
	}
	root := p.View
	overlays := root.Overlays()
	layoutRan := root.HasDirty(render.DirtyLayout | render.ChildNeedsLayout)
	if layoutRan {
		viewport := root.ViewportSize()

		ctx := p.Context
		ctx.Tracer = tracer
		render.LayoutPhase(ctx, root, viewport)

		clampScrollOffsets(root)
		for _, overlay := range overlays {
			clampScrollOffsets(overlay)
		}

		root.ClearDirtyRecursive(render.DirtyLayout | render.ChildNeedsLayout)
		for _, overlay := range overlays {
			overlay.ClearDirtyRecursive(render.DirtyLayout | render.ChildNeedsLayout)
		}
	}

	focused := p.Document.ActiveElement()
	if p.Document.IsElementFocused(focused) {
		if el, ok := focused.(dom.CaretOwner); ok {
			el.ScrollCursorIntoView()
		}
	}

	return layoutRan
}

// NeedsFrame reports pending tree work or an outstanding surface request.
func (p *Pipeline[S, C, Surf]) NeedsFrame() bool {
	needsSync, needsStyle := p.pendingDOMWork()
	const styleFlags = render.DirtyStyle | render.ChildNeedsStyle
	const layoutFlags = render.DirtyLayout | render.ChildNeedsLayout
	const flags = styleFlags | layoutFlags | paintFlags
	return p.deferred || needsSync || needsStyle || p.View.HasDirty(flags)
}

func clampScrollOffsets(ro render.Object) {
	if ro == nil {
		return
	}
	clampElementScroll(ro)
	if ro.Flags()&(render.DirtyLayout|render.ChildNeedsLayout) != 0 {
		for child := ro.FirstChild(); child != nil; child = child.NextSibling() {
			clampScrollOffsets(child)
		}
	}
}

func clampElementScroll(ro render.Object) {
	el, ok := ro.LogicalNode().(dom.Element)
	if !ok {
		return
	}
	if owner, ok := el.(dom.CaretOwner); ok && owner.ProvidesCursor() {
		return
	}
	currX, currY := el.Scroll()
	if currX != 0 || currY != 0 {
		maxSX, maxSY := ro.MaxScroll()
		clampedX := max(0, min(currX, float32(maxSX)))
		clampedY := max(0, min(currY, float32(maxSY)))
		if clampedX != currX || clampedY != currY {
			internaldom.ApplyLayoutScroll(el, clampedX, clampedY)
		}
	}
}
