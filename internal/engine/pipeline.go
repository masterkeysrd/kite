package engine

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/engine/frameloop"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/trace"
)

// Painter records a laid-out tree into a surface.
type Painter[Surf any] interface {
	Paint(view *render.RenderView, s Surf)
}

// Target lends a surface for one frame. A zero surface defers the frame.
type Target[Surf any] interface {
	BeginFrame() Surf
	EndFrame() error
}

const paintFlags = render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint

// Pipeline owns the render tree and runs the five stages for one document.
// Surf is comparable so the zero surface from BeginFrame is detected with ==.
type Pipeline[S any, C comparable, Surf comparable] struct {
	Document dom.Document
	View     *render.RenderView
	Resolver *styler.Resolver[S, C]
	Context  *layout.Context
	Focus    *focus.Manager
	Bounds   func(dom.Node) (layout.Rect, bool)
	Painter  Painter[Surf]
	Target   Target[Surf]
	active   bool
	deferred bool
	treeState
	styleStack []render.Object
}

var _ frameloop.FrameRunner = (*Pipeline[struct{}, struct{}, any])(nil)

// Render updates the tree, records a frame when possible and returns the commit error.
func (p *Pipeline[S, C, Surf]) Render(t *trace.Tracer) error {
	p.active = true
	t.Record("Phase:Sync", p.Sync)
	t.Record("Phase:Style", p.Style)
	t.Record("Phase:Layout", func() { p.Layout(t) })
	p.active = false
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
func (p *Pipeline[S, C, Surf]) Commit() error { return p.Target.EndFrame() }

// Deferred reports whether the last frame is waiting for a surface.
func (p *Pipeline[S, C, Surf]) Deferred() bool { return p.deferred }

// Sync projects structural changes into the render tree and reconciles focus.
func (p *Pipeline[S, C, Surf]) Sync() {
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

	// Clean up disconnected focus target.
	if focused := p.Focus.Current(); focused != nil && !focused.IsConnected() {
		p.Focus.Blur()
	}

	p.Focus.SetInitialFocus()
}

func (p *Pipeline[S, C, Surf]) propagateStyleDirty(root render.Object) {
	if root == nil {
		return
	}

	p.styleStack = append(p.styleStack[:0], root)

	for len(p.styleStack) > 0 {
		idx := len(p.styleStack) - 1
		ro := p.styleStack[idx]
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

	focused := p.Focus.Current()
	if focused != nil {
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
	if n := ro.LogicalNode(); n != nil {
		if el, ok := n.(dom.Element); ok {
			if owner, ok := el.(dom.CaretOwner); !ok || !owner.ProvidesCursor() {
				currX, currY := el.Scroll()
				if currX != 0 || currY != 0 {
					maxSX, maxSY := ro.MaxScroll()
					clampedX := max(0, min(currX, float32(maxSX)))
					clampedY := max(0, min(currY, float32(maxSY)))
					if clampedX != currX || clampedY != currY {
						el.ScrollTo(clampedX, clampedY)
					}
				}
			}
		}
	}
	if ro.Flags()&(render.DirtyLayout|render.ChildNeedsLayout) != 0 {
		for child := ro.FirstChild(); child != nil; child = child.NextSibling() {
			clampScrollOffsets(child)
		}
	}
}
