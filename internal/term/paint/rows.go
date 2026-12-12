package paint

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

func (fb *Canvas) readRow(pt geom.CellPoint, width int) []backend.Cell {
	if cap(fb.row) < width {
		fb.row = make([]backend.Cell, width)
	}
	return fb.target.ReadRow(pt, fb.row[:width])
}

func (fb *Canvas) updateRows(rect geom.CellRect, update func([]backend.Cell)) {
	r := rect.Intersect(fb.bounds)
	pt := r.Origin
	for range r.Size.Height {
		row := fb.readRow(pt, r.Size.Width)
		update(row)
		fb.target.WriteRow(pt, row)
		if len(fb.borders.slots) != 0 {
			start := fb.borders.index(pt)
			for i, slot := range fb.borders.slots[start : start+len(row)] {
				if slot != 0 {
					fb.borders.entries[slot-1].Cell.Cell = row[i]
				}
			}
		}
		pt.Y++
	}
}

func (fb *Canvas) backdrop(c color.Color) color.NRGBA {
	if n := toNRGBA(c); n.A != 0 {
		return n
	}
	return color.NRGBA(fb.DefaultBg())
}

func (fb *Canvas) foreground(c *backend.Cell) color.Color {
	if (c.Content == "" || c.Content == " ") &&
		c.Style&(AttrUnderline|AttrStrikethrough|AttrInverse) == 0 {
		return nil
	}
	if c.Fg == nil || style.IsTerminalDefault(c.Fg) {
		return fb.defaultFgColor()
	}
	if isTransparent(c.Fg) {
		return nil
	}
	return c.Fg
}

func (fb *Canvas) composite(parent, child color.Color, mode blend.Mode) color.Color {
	if mode == blend.Normal {
		return fb.blendColors(parent, child)
	}
	if child == nil || isTransparent(child) {
		return parent
	}
	if style.IsTerminalDefault(child) {
		return child
	}
	return fb.blendModeNRGBA(fb.backdrop(parent), toNRGBA(child), mode)
}

func (fb *Canvas) compositeGlyph(c *backend.Cell, bg color.Color, mode blend.Mode) {
	c.Bg = fb.composite(bg, c.Bg, mode)
	if mode == blend.Normal {
		if isTranslucent(c.Fg) {
			c.Fg = fb.blendColors(c.Bg, c.Fg)
		}
	} else if c.Fg != nil && !style.IsTerminalDefault(c.Fg) && !isTransparent(c.Fg) {
		c.Fg = fb.composite(c.Bg, c.Fg, mode)
	}
}

func (fb *Canvas) setBlended(pt geom.CellPoint, c Cell, mode blend.Mode, group uint16) {
	row := fb.readRow(pt, 1)
	if len(row) == 0 {
		return
	}
	fb.compositeGlyph(&c.Cell, row[0].Bg, mode)
	row[0] = c.Cell
	fb.target.WriteRow(pt, row)
	fb.borders.record(pt, c, group)
}

func (fb *Canvas) fill(r geom.CellRect, bg color.Color, mode blend.Mode) {
	if isTranslucent(bg) {
		fb.updateRows(r, func(row []backend.Cell) {
			for i := range row {
				fb.scrim(&row[i], bg, mode)
			}
		})
		return
	}
	r = r.Intersect(fb.bounds)
	if r.Size.Width <= 0 || r.Size.Height <= 0 {
		return
	}
	cell := backend.Cell{Content: " ", Width: 1, Fg: color.Transparent, Bg: bg}
	if mode == blend.Normal {
		fb.target.Fill(r, cell)
	} else {
		fb.updateRows(r, func(row []backend.Cell) {
			for i := range row {
				cell.Bg = fb.composite(row[i].Bg, bg, mode)
				row[i] = cell
			}
		})
	}
	if len(fb.borders.slots) != 0 {
		for range r.Size.Height {
			fb.borders.erase(r.Origin, r.Size.Width)
			r.Origin.Y++
		}
	}
}

func (fb *Canvas) scrim(c *backend.Cell, bg color.Color, mode blend.Mode) {
	c.Bg = fb.composite(c.Bg, bg, mode)
	if fg := fb.foreground(c); fg != nil {
		c.Fg = fb.composite(fg, bg, mode)
	}
}

// BlendBackdrop composites a scrim without replacing visible glyphs.
func (fb *Canvas) BlendBackdrop(x, y int, bg color.Color) {
	if bg != nil && !isTransparent(bg) && !style.IsTerminalDefault(bg) {
		fb.fill(singleCell(x, y), bg, blend.Normal)
	}
}

func singleCell(x, y int) geom.CellRect {
	return geom.CellRect{
		Origin: geom.CellPoint{X: x, Y: y},
		Size:   geom.CellSize{Width: 1, Height: 1},
	}
}

// ApplyBackdropFilter transforms the visible foreground and background at (x, y).
func (fb *Canvas) ApplyBackdropFilter(x, y int, m blend.Matrix) {
	if !m.IsIdentity() {
		fb.filter(singleCell(x, y), m)
	}
}

func (fb *Canvas) filter(rect geom.CellRect, m blend.Matrix) {
	fb.updateRows(rect, func(row []backend.Cell) {
		for i := range row {
			c := &row[i]
			c.Bg = fb.boxNRGBA(m.ApplyNRGBA(fb.backdrop(c.Bg)))
			if fg := fb.foreground(c); fg != nil {
				c.Fg = fb.boxNRGBA(m.ApplyNRGBA(toNRGBA(fg)))
			}
		}
	})
}
