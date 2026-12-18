package paint

import (
	"maps"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/render"
)

// Recorder returns an independent painter on the document loop. The new texture
// table makes a capture replayable without any earlier presentation frames.
func (p *Painter) Recorder(now time.Time) *Painter {
	r := NewShared(p.Fonts, p.rasters)
	r.animEpochs = maps.Clone(p.animEpochs)
	r.canvas = p.canvas
	r.sceneTransparency = p.sceneTransparency
	r.CaretHidden = p.CaretHidden
	r.HoveredScrollbar = p.HoveredScrollbar
	r.ActiveScrollbar = p.ActiveScrollbar
	r.Now = now

	return r
}

// PaintOverlay records only the overlay fragment at the local origin on the document loop.
func (p *Painter) PaintOverlay(root render.Object, list *backend.DisplayList) {
	p.Scene.Begin(list)
	p.surf = p.Scene.surface()
	p.fragment(root.Fragment(), geom.Point{}, nil)
	p.flushOutlines(0)
	p.Scene.End()
}
