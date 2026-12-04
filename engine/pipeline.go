package engine

import (
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/paint"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/tui"
	kitelog "github.com/masterkeysrd/kite/log"
)

// Pipeline defines the core phases of the Kite rendering engine.
// Abstracting these into an interface allows for decorators like a Profiler
// to wrap the standard execution loop without polluting the core logic.
type Pipeline interface {
	Sync(e *Engine)
	Tasks(e *Engine)
	Style(e *Engine)
	Layout(e *Engine) bool // returns layoutRan
	Paint(e *Engine, layoutRan bool)
}

// StandardPipeline is the default implementation of the Kite rendering pipeline.
type StandardPipeline struct {
	styleStack []render.Object
	layoutCtx  *layout.Context
}

func (p *StandardPipeline) Sync(e *Engine) {
	dn := internaldom.AsDirty(e.document)
	if dn.NeedsSync() || dn.ChildNeedsSync() {
		e.syncRenderTree(e.document, e.renderView)
		e.syncOverlays(e.document)
	} else {
		for overlay := range e.document.Overlays() {
			od := internaldom.AsDirty(overlay)
			if od.NeedsSync() || od.ChildNeedsSync() {
				e.syncOverlays(e.document)
				break
			}
		}
	}

	// Clean up disconnected focus target.
	if focused := e.focusManager.Current(); focused != nil && !focused.IsConnected() {
		e.focusManager.Blur()
	}

	e.focusManager.SetInitialFocus()
}

func (p *StandardPipeline) Tasks(e *Engine) {
	e.scheduler.drainMacrotasks(e.macroTaskBudget)
	e.scheduler.drainMicrotasks()
}

func (p *StandardPipeline) propagateStyleDirty(root render.Object) {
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
				if !de.HasDirtyStyleChild() {
					de.ClearStyleFlags()
					skipChildren = true
				} else {
					de.ClearStyleFlags()
				}
			} else if dn := internaldom.AsDirty(n); dn != nil {
				if !dn.HasDirtyStyleChild() {
					dn.ClearStyleFlags()
					skipChildren = true
				} else {
					dn.ClearStyleFlags()
				}
			}
		}

		if !skipChildren {
			for child := range ro.Children() {
				p.styleStack = append(p.styleStack, child)
			}
		}
	}
}

func (p *StandardPipeline) Style(e *Engine) {
	p.propagateStyleDirty(e.renderView)
	for _, overlay := range e.renderView.Overlays() {
		p.propagateStyleDirty(overlay)
	}

	e.resolver.ResolveTree(e.renderView, nil, false)

	for _, overlay := range e.renderView.Overlays() {
		e.resolver.ResolveTree(overlay, nil, false)
	}

	// Clean logical node style flags after resolution.
	// Since ResolveTree clears DirtyStyle on render objects, we still need to clear
	// the logical flags that triggered it.
	// TODO: Maybe ResolveTree should also clear logical flags?
	// For now, let's keep it consistent with how it was.
	dn := internaldom.AsDirty(e.document)
	dn.ClearStyleFlags()
	for overlayEl := range e.document.Overlays() {
		if de := internaldom.AsDirtyElement(overlayEl); de != nil {
			de.ClearDirtyStyle()
			de.ClearStyleFlags()
		}
	}
}

func (p *StandardPipeline) Layout(e *Engine) bool {
	root := e.renderView
	overlays := root.Overlays()
	rootFlags := root.Flags()
	layoutRan := false

	anyOverlayDirty := false
	for _, o := range overlays {
		if o.Flags()&(render.DirtyLayout|render.ChildNeedsLayout) != 0 {
			anyOverlayDirty = true
			break
		}
	}

	if anyOverlayDirty || rootFlags&(render.DirtyLayout|render.ChildNeedsLayout) != 0 {
		layoutRan = true
		viewport := root.ViewportSize()
		if p.layoutCtx == nil {
			p.layoutCtx = tui.NewLayoutContext()
		}
		ctx := p.layoutCtx
		ctx.Tracer = e.Tracer()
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

	focused := e.focusManager.Current()
	if focused != nil {
		if el, ok := focused.(interface{ ScrollCursorIntoView() }); ok {
			el.ScrollCursorIntoView()
		}
	}

	return layoutRan
}

func (p *StandardPipeline) Paint(e *Engine, layoutRan bool) {
	root := e.renderView
	overlays := root.Overlays()

	anyOverlayDirty := false
	for _, o := range overlays {
		if o.Flags()&(render.DirtyPaint|render.DirtyScroll|render.ChildNeedsPaint) != 0 {
			anyOverlayDirty = true
			break
		}
	}

	// Always update selection if it might have changed.
	// For now, we update it if any paint is needed.
	// Selection change itself doesn't (yet) mark paint dirty automatically.
	// We might need to add that to selectionImpl.changed().
	selection := e.resolveSelection()

	needsPaint := anyOverlayDirty || root.Flags()&(render.DirtyPaint|render.DirtyScroll|render.ChildNeedsPaint) != 0 || len(selection) > 0
	if needsPaint || e.resolveCursor() != e.lastCursorState {
		if e.inline {
			viewport := geom.SizeAs[int](root.ViewportSize())
			frameHeight := 0
			if frag := root.Fragment(); frag != nil {
				frameHeight = int(frag.Size.Height)
			}
			if viewport.Height > 0 && frameHeight > viewport.Height {
				frameHeight = viewport.Height
			}
			fbSize := e.frameBuffer.Bounds().Size
			if fbSize.Width != viewport.Width || fbSize.Height != frameHeight {
				e.frameBuffer = paint.NewFrameBuffer(0, 0, viewport.Width, frameHeight)
			}
		}

		e.frameBuffer.Reset()
		e.frameBuffer.BumpVersion()

		e.paintCtx.Tracer = e.Tracer()
		e.paintCtx.Selection = selection
		ctx := &e.paintCtx
		e.paintEngine.PaintFragment(ctx, root.Fragment(), e.inlineRootOffset(), e.frameBuffer)
		for _, overlay := range overlays {
			e.paintEngine.PaintFragment(ctx, overlay.Fragment(), overlay.Offset(), e.frameBuffer)
		}
		e.paintEngine.ResolveBorders(ctx, e.frameBuffer)
		e.paintEngine.ApplySelection(e.frameBuffer, ctx.Selection)

		cursor := e.resolveCursor()
		if !e.terminalGate.TryLock() {
			return
		}
		defer e.terminalGate.Unlock()
		e.updateHardwareCursor(cursor)

		// Bridge to agnostic backend.
		surface := e.backend.BeginFrame()
		if e.inline {
			if s, ok := surface.(interface{ Resize(int, int) }); ok {
				viewport := geom.SizeAs[int](root.ViewportSize())
				frameHeight := 0
				if frag := root.Fragment(); frag != nil {
					frameHeight = int(frag.Size.Height)
				}
				if viewport.Height > 0 && frameHeight > viewport.Height {
					frameHeight = viewport.Height
				}
				s.Resize(viewport.Width, frameHeight)
			}
		}
		bounds := e.frameBuffer.Bounds()
		for y := 0; y < bounds.Size.Height; y++ {
			for x := 0; x < bounds.Size.Width; x++ {
				cell := e.frameBuffer.CellAt(bounds.Origin.X+x, bounds.Origin.Y+y)
				surface.Set(x, y, cell.Cell)
			}
		}

		if err := e.backend.EndFrame(); err != nil {
			kitelog.Warn("failed to end frame", "error", err)
		}
		root.ClearDirtyRecursive(render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint)
		for _, overlay := range overlays {
			overlay.ClearDirtyRecursive(render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint)
		}
		e.paintCtx.Selection = nil
		e.paintCtx.Tracer = nil
		e.frameVersion++
	}
}

// ProfilingPipeline wraps a Pipeline and records phase durations using a trace.Tracer.
type ProfilingPipeline struct {
	wrapped Pipeline
}

func (p *ProfilingPipeline) Sync(e *Engine) {
	defer e.Tracer().Begin("Phase:Sync")()
	p.wrapped.Sync(e)
}

func (p *ProfilingPipeline) Tasks(e *Engine) {
	defer e.Tracer().Begin("Phase:Tasks")()
	p.wrapped.Tasks(e)
}

func (p *ProfilingPipeline) Style(e *Engine) {
	defer e.Tracer().Begin("Phase:Style")()
	p.wrapped.Style(e)
}

func (p *ProfilingPipeline) Layout(e *Engine) bool {
	defer e.Tracer().Begin("Phase:Layout")()
	return p.wrapped.Layout(e)
}

func (p *ProfilingPipeline) Paint(e *Engine, layoutRan bool) {
	defer e.Tracer().Begin("Phase:Paint")()
	p.wrapped.Paint(e, layoutRan)
}

func clampScrollOffsets(ro render.Object) {
	if ro == nil {
		return
	}
	if n := ro.LogicalNode(); n != nil {
		if el, ok := n.(dom.Element); ok {
			if !el.ProvidesCursor() {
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
