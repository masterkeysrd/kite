package engine

import (
	"github.com/masterkeysrd/kite/core/geom"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term/paint"
	"github.com/masterkeysrd/kite/term/backend"
)

type terminalFrames struct {
	engine  *Engine
	surface backend.Surface
	locked  bool
}

var _ shared.Painter[*paint.FrameBuffer] = (*terminalFrames)(nil)
var _ shared.Target[*paint.FrameBuffer] = (*terminalFrames)(nil)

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

// BeginFrame reuses clean cells or reserves the terminal for a repaint.
func (f *terminalFrames) BeginFrame() *paint.FrameBuffer {
	e := f.engine
	root := e.renderView
	selection := e.resolveSelection()
	if !root.HasDirty(paintFlags) && len(selection) == 0 && e.resolveCursor() == e.lastCursorState {
		return e.frameBuffer
	}
	if !e.terminalGate.TryLock() {
		return nil
	}
	f.locked = true
	f.surface = e.backend.BeginFrame()
	if f.surface == nil {
		f.release()
		return nil
	}
	if e.inline {
		size := inlineSize(root)
		if size != e.frameBuffer.Bounds().Size {
			e.frameBuffer = paint.NewFrameBuffer(0, 0, size.Width, size.Height)
		}
		if s, ok := f.surface.(interface{ Resize(int, int) }); ok {
			s.Resize(size.Width, size.Height)
		}
	}
	e.paintCtx.Selection = selection
	return e.frameBuffer
}

func (f *terminalFrames) release() {
	if f.locked {
		f.engine.paintCtx.Selection = nil
		f.engine.paintCtx.Tracer = nil
		f.surface = nil
		f.locked = false
		f.engine.terminalGate.Unlock()
	}
}

// Paint records the root and overlays into the cell buffer.
func (f *terminalFrames) Paint(root *render.RenderView, buf *paint.FrameBuffer) {
	if f.surface == nil {
		return
	}
	e := f.engine
	buf.SetColorScheme(e.colorScheme)
	buf.Reset()
	buf.BumpVersion()
	ctx := &e.paintCtx
	ctx.Tracer = e.Tracer()
	e.paintEngine.Now = e.clock.Now()
	e.paintEngine.BeginFrame()
	e.paintEngine.HighlightTarget = e.RenderObject(e.HighlightedNode())
	e.paintEngine.HoveredScrollbar = e.scrollbars.HoveredTarget(e.RenderObject)
	e.paintEngine.ActiveScrollbar = e.scrollbars.ActiveTarget(e.RenderObject)
	e.paintEngine.PaintFragment(ctx, root.Fragment(), e.inlineRootOffset(), buf)
	for _, overlay := range root.Overlays() {
		e.paintEngine.PaintFragment(ctx, overlay.Fragment(), overlay.Offset(), buf)
	}
	e.paintEngine.ResolveBorders(ctx, buf)
	e.paintEngine.PruneAnimations(root)
	e.paintEngine.ApplySelection(buf, ctx.Selection)
	e.paintEngine.PaintHighlight(buf)
}

// EndFrame copies changed frames to the backend and updates the hardware cursor.
func (f *terminalFrames) EndFrame() error {
	if f.surface == nil {
		return nil
	}
	defer f.release()
	e := f.engine
	e.updateHardwareCursor(e.resolveCursor())
	bounds := e.frameBuffer.Bounds()
	for y := 0; y < bounds.Size.Height; y++ {
		for x := 0; x < bounds.Size.Width; x++ {
			cell := e.frameBuffer.CellAt(bounds.Origin.X+x, bounds.Origin.Y+y)
			f.surface.Set(x, y, cell.Cell)
		}
	}
	err := e.backend.EndFrame()
	e.frameVersion++
	e.updatePaintAnimations()
	return err
}
