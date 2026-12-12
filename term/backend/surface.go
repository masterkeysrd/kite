package backend

import "github.com/masterkeysrd/kite/core/geom"

// Clip shares the buffer's cells within the intersection with r.
func (b *Buffer) Clip(r geom.CellRect) Surface {
	return &region{buffer: b, bounds: b.Bounds().Intersect(r)}
}

// Fill sets the visible cells of r to c.
func (b *Buffer) Fill(r geom.CellRect, c Cell) {
	r = b.Bounds().Intersect(r)
	start := r.Origin.Y*b.Width + r.Origin.X
	if r.Size.Width == b.Width && c == (Cell{}) {
		clear(b.Cells[start : start+b.Width*r.Size.Height])
		return
	}
	for range r.Size.Height {
		row := b.Cells[start : start+r.Size.Width]
		for i := range row {
			row[i] = c
		}
		start += b.Width
	}
}

// ReadRow copies the visible span into the prefix of dst and returns it.
func (b *Buffer) ReadRow(p geom.CellPoint, dst []Cell) []Cell {
	if p.Y < 0 || p.Y >= b.Height || p.X >= b.Width || p.X <= -len(dst) {
		return dst[:0]
	}
	left := max(0, p.X)
	n := min(len(dst)-(left-p.X), b.Width-left)
	start := p.Y*b.Width + left
	if n == 1 {
		dst[0] = b.Cells[start]
	} else {
		copy(dst, b.Cells[start:start+n])
	}
	return dst[:n]
}

// WriteRow replaces the visible span of cells starting at p.
func (b *Buffer) WriteRow(p geom.CellPoint, cells []Cell) {
	if p.Y < 0 || p.Y >= b.Height || p.X >= b.Width || p.X <= -len(cells) {
		return
	}
	left := max(0, p.X)
	start := p.Y*b.Width + left
	if len(cells) == 1 {
		b.Cells[start] = cells[0]
		return
	}
	copy(b.Cells[start:start+b.Width-left], cells[left-p.X:])
}

type region struct {
	buffer *Buffer
	bounds geom.CellRect
}

var _ Surface = (*region)(nil)

func (r *region) Bounds() geom.CellRect { return r.bounds }

func (r *region) Clip(rect geom.CellRect) Surface {
	return r.buffer.Clip(r.bounds.Intersect(rect))
}

func (r *region) Set(x, y int, c Cell) {
	if r.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		r.buffer.Set(x, y, c)
	}
}

func (r *region) CellAt(x, y int) Cell {
	if !r.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return Cell{}
	}
	return r.buffer.CellAt(x, y)
}

func (r *region) Fill(rect geom.CellRect, c Cell) {
	r.buffer.Fill(r.bounds.Intersect(rect), c)
}

func (r *region) span(p geom.CellPoint, n int) (geom.CellPoint, int, int) {
	left := r.bounds.Origin.X
	if p.X <= left-n {
		return p, 0, 0
	}
	skip := max(0, left-p.X)
	p.X += skip
	if !r.bounds.Contains(p) {
		return p, 0, 0
	}
	return p, skip, min(n-skip, left+r.bounds.Size.Width-p.X)
}

func (r *region) ReadRow(p geom.CellPoint, dst []Cell) []Cell {
	p, _, n := r.span(p, len(dst))
	return r.buffer.ReadRow(p, dst[:n])
}

func (r *region) WriteRow(p geom.CellPoint, cells []Cell) {
	p, skip, n := r.span(p, len(cells))
	r.buffer.WriteRow(p, cells[skip:skip+n])
}
