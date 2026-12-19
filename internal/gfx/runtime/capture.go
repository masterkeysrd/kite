package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Record paints the current document or one attached overlay on the document
// loop without consuming a presentation token. Missing overlays return nil.
func (e *Window) Record(overlay dom.Element, size geom.Size) *backend.DisplayList {
	e.layout.EnsureFreshLayout()
	if restore := internaldom.EnterPhase(e.Document(), internaldom.Paint); restore != nil {
		defer restore()
	}
	w, h, scale := ViewportSize(e)
	list := backend.NewDisplayList()
	p := e.painter.Recorder(e.clock.Now())
	if overlay != nil {
		for _, root := range e.tree.Overlays() {
			if root.LogicalNode() == overlay && root.Fragment() != nil {
				list.SetViewport(size, scale)
				p.PaintOverlay(root, list)

				return list
			}
		}

		return nil
	}
	list.SetViewport(geom.Size{Width: w, Height: h}, scale)
	p.Scene.Begin(list)
	p.Paint(e.tree, e.resolveSelection(e.tree))
	p.Scene.End()

	return list
}
