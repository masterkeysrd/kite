package engine

import (
	"github.com/masterkeysrd/kite/core/geom"
	kitelog "github.com/masterkeysrd/kite/core/log"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term/paint"
	"github.com/masterkeysrd/kite/internal/trace"
)

type tuiPresenter struct{ engine *Engine }

var _ shared.Presenter = tuiPresenter{}

const paintFlags = render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint

func (p tuiPresenter) NeedsPresent(view *render.RenderView) bool {
	return p.engine.cursorWasOverridden || view.HasDirty(paintFlags)
}

func inlineSize(view *render.RenderView) geom.CellSize {
	size := geom.SizeAs[int](view.ViewportSize())
	height := 0
	if f := view.Fragment(); f != nil {
		height = int(f.Size.Height)
	}
	if size.Height > 0 {
		height = min(height, size.Height)
	}
	size.Height = height
	return size
}

func (p tuiPresenter) Present(tracer *trace.Tracer, root *render.RenderView, _ bool) {
	e := p.engine
	overlays := root.Overlays()

	selection := e.resolveSelection()

	if !root.HasDirty(paintFlags) && len(selection) == 0 && e.resolveCursor() == e.lastCursorState {
		return
	}
	if e.inline {
		size := inlineSize(root)
		if size != e.frameBuffer.Bounds().Size {
			e.frameBuffer = paint.NewFrameBuffer(0, 0, size.Width, size.Height)
		}
	}

	e.frameBuffer.SetColorScheme(e.colorScheme)
	e.frameBuffer.Reset()
	e.frameBuffer.BumpVersion()

	e.paintCtx.Tracer = tracer
	e.paintCtx.Selection = selection
	ctx := &e.paintCtx
	e.paintEngine.Now = e.clock.Now()
	e.paintEngine.BeginFrame()
	e.paintEngine.HighlightTarget = e.RenderObject(e.HighlightedNode())
	e.paintEngine.HoveredScrollbar = e.scrollbars.HoveredTarget(e.RenderObject)
	e.paintEngine.ActiveScrollbar = e.scrollbars.ActiveTarget(e.RenderObject)
	e.paintEngine.PaintFragment(ctx, root.Fragment(), e.inlineRootOffset(), e.frameBuffer)
	for _, overlay := range overlays {
		e.paintEngine.PaintFragment(ctx, overlay.Fragment(), overlay.Offset(), e.frameBuffer)
	}
	e.paintEngine.ResolveBorders(ctx, e.frameBuffer)
	e.paintEngine.PruneAnimations(root)
	e.paintEngine.ApplySelection(e.frameBuffer, ctx.Selection)
	e.paintEngine.PaintHighlight(e.frameBuffer)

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
			size := inlineSize(root)
			s.Resize(size.Width, size.Height)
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
	root.ClearDirtyRecursive(paintFlags)
	for _, overlay := range overlays {
		overlay.ClearDirtyRecursive(paintFlags)
	}
	e.paintCtx.Selection = nil
	e.paintCtx.Tracer = nil
	e.frameVersion++
	e.updatePaintAnimations()
}
