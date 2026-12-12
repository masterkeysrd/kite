package engine

import (
	"github.com/masterkeysrd/kite/core/geom"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term/paint"
	"github.com/masterkeysrd/kite/term/backend"
)

type terminalTarget struct {
	engine *Engine
	canvas paint.Canvas
	locked bool
}

type terminalPainter struct {
	engine *Engine
}

var _ shared.Painter[*paint.Canvas] = (*terminalPainter)(nil)
var _ shared.Target[*paint.Canvas] = (*terminalTarget)(nil)

const paintFlags = render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint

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

// BeginFrame returns an unbound canvas for clean frames and nil for deferrals.
func (f *terminalTarget) BeginFrame() *paint.Canvas {
	e := f.engine
	root := e.renderView
	selection := e.resolveSelection()
	clean := !root.HasDirty(paintFlags) && len(selection) == 0
	if clean && e.resolveCursor() == e.lastCursorState {
		return &f.canvas
	}
	if !e.terminalGate.TryLock() {
		return nil
	}
	f.locked = true
	var surface backend.Surface
	if e.inline {
		surface = e.backend.BeginInlineFrame(inlineSize(root))
	} else {
		surface = e.backend.BeginFrame()
	}
	if surface == nil {
		f.release()
		return nil
	}
	f.canvas.Bind(surface)
	e.paintCtx.Selection = selection
	return &f.canvas
}

func (f *terminalTarget) release() {
	if f.locked {
		f.engine.paintCtx.Selection = nil
		f.engine.paintCtx.Tracer = nil
		f.canvas.Release()
		f.locked = false
		f.engine.terminalGate.Unlock()
	}
}

// Paint composites the document and overlays directly on the backend surface.
func (p *terminalPainter) Paint(root *render.RenderView, canvas *paint.Canvas) {
	if !canvas.Bound() {
		return
	}
	e := p.engine
	canvas.SetColorScheme(e.colorScheme)
	ctx := &e.paintCtx
	ctx.Tracer = e.Tracer()
	e.paintEngine.Now = e.clock.Now()
	e.paintEngine.BeginFrame()
	e.paintEngine.HighlightTarget = e.RenderObject(e.HighlightedNode())
	e.paintEngine.HoveredScrollbar = e.scrollbars.HoveredTarget(e.RenderObject)
	e.paintEngine.ActiveScrollbar = e.scrollbars.ActiveTarget(e.RenderObject)
	e.paintEngine.PaintFragment(ctx, root.Fragment(), e.inlineRootOffset(), canvas)
	for _, overlay := range root.Overlays() {
		e.paintEngine.PaintFragment(ctx, overlay.Fragment(), overlay.Offset(), canvas)
	}
	e.paintEngine.ResolveBorders(ctx, canvas)
	e.paintEngine.PruneAnimations(root)
	e.paintEngine.ApplySelection(canvas, ctx.Selection)
	e.paintEngine.PaintHighlight(canvas)
}

// EndFrame commits the painted surface and hardware cursor together.
func (f *terminalTarget) EndFrame() error {
	if !f.locked {
		return nil
	}
	defer f.release()
	e := f.engine
	e.updateHardwareCursor(e.resolveCursor())
	err := e.backend.EndFrame()
	e.frameVersion++
	e.updatePaintAnimations()
	return err
}
