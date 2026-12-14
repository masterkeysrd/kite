package paint

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term/bitmap"
	"github.com/masterkeysrd/kite/term/backend"
)

func (p *PaintEngine) paintBitmap(
	r *render.Replaced,
	box geom.CellRect,
	alpha float32,
	mode blend.Mode,
) {
	g, ok := r.Source.Content.(*bitmap.Grid)
	if !ok {
		return
	}

	box.Size.Width = min(box.Size.Width, g.Size.Width)
	box.Size.Height = min(box.Size.Height, g.Size.Height)

	fb := p.rootSurface
	visible := box.Intersect(fb.Bounds())
	for row := range visible.Size.Height {
		y := visible.Origin.Y + row
		start := (y-box.Origin.Y)*g.Size.Width + visible.Origin.X - box.Origin.X
		for col := range visible.Size.Width {
			src := g.Cells[start+col]
			if src.Glyph == "" {
				continue
			}
			fg, bg := fb.boxNRGBA(src.Ink), fb.boxNRGBA(src.Paper)
			if alpha < 1 {
				fg, bg = fb.scaledColor(fg, alpha), fb.scaledColor(bg, alpha)
			}
			cell := backend.Cell{
				Content: src.Glyph,
				Width:   1,
				Fg:      fg,
				Bg:      bg,
			}
			p.setCellMode(visible.Origin.X+col, y, Cell{Cell: cell}, mode)
		}
	}
}
