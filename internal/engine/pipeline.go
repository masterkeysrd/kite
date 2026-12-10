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

type Presenter interface {
	NeedsPresent(*render.RenderView) bool
	Present(*trace.Tracer, *render.RenderView, bool)
}

type LayoutPipeline[S any, C comparable] struct {
	Document  dom.Document
	View      *render.RenderView
	Resolver  *styler.Resolver[S, C]
	Context   *layout.Context
	Focus     *focus.Manager
	Bounds    func(dom.Node) (layout.Rect, bool)
	Presenter Presenter
	active    bool
	treeState
	styleStack []render.Object
}

var _ frameloop.FrameRunner = (*LayoutPipeline[struct{}, struct{}])(nil)

func (p *LayoutPipeline[S, C]) RunFrame(t *trace.Tracer) {
	p.active = true
	var ran bool
	if t == nil {
		p.Sync()
		p.Style()
		ran = p.Layout(nil)
		p.active = false
		p.Presenter.Present(nil, p.View, ran)
		return
	}
	t.Record("Phase:Sync", func() { p.Sync() })
	t.Record("Phase:Style", func() { p.Style() })
	t.Record("Phase:Layout", func() { ran = p.Layout(t) })
	p.active = false
	t.Record("Phase:Paint", func() { p.Presenter.Present(t, p.View, ran) })
}

func (p *LayoutPipeline[S, C]) Sync() {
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

func (p *LayoutPipeline[S, C]) propagateStyleDirty(root render.Object) {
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

func (p *LayoutPipeline[S, C]) Style() {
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

func (p *LayoutPipeline[S, C]) Layout(tracer *trace.Tracer) bool {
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

func (p *LayoutPipeline[S, C]) NeedsFrame() bool {
	needsSync, needsStyle := p.pendingDOMWork()
	if needsSync || needsStyle {
		return true
	}
	return p.View.HasDirty(render.DirtyStyle|render.ChildNeedsStyle|render.DirtyLayout|render.ChildNeedsLayout) || p.Presenter.NeedsPresent(p.View)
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
