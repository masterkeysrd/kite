package paint

import "github.com/masterkeysrd/kite/core/geom"

type borderEntry struct {
	Cell
	point     geom.CellPoint
	index     int
	group     uint16
	collapsed bool
}

type borderIndex struct {
	bounds    geom.CellRect
	stride    int
	slots     []int
	entries   []borderEntry
	collapsed bool
}

func (b *borderIndex) reset(bounds geom.CellRect) {
	clear(b.slots)
	b.slots = b.slots[:0]
	b.entries = b.entries[:0]
	b.bounds = bounds
	b.stride = bounds.Size.Width + 2
}

func (b *borderIndex) index(pt geom.CellPoint) int {
	return (pt.Y-b.bounds.Origin.Y+1)*b.stride + pt.X - b.bounds.Origin.X + 1
}

func (b *borderIndex) at(pt geom.CellPoint) *borderEntry {
	if len(b.slots) != 0 {
		if slot := b.slots[b.index(pt)]; slot != 0 {
			return &b.entries[slot-1]
		}
	}
	return nil
}

func (b *borderIndex) record(pt geom.CellPoint, c Cell, group uint16) {
	if c.BorderStyle == BorderNone {
		if entry := b.at(pt); entry != nil {
			entry.BorderStyle = BorderNone
		}
		return
	}
	if len(b.slots) == 0 {
		n := b.stride * (b.bounds.Size.Height + 2)
		if cap(b.slots) < n {
			b.slots = make([]int, n)
		}
		b.slots = b.slots[:n]
	}
	idx := b.index(pt)
	slot := b.slots[idx]
	if slot == 0 {
		b.entries = append(b.entries, borderEntry{point: pt, index: idx})
		slot = len(b.entries)
		b.slots[idx] = slot
	}
	entry := &b.entries[slot-1]
	entry.Cell = c
	entry.group = max(1, group)
	entry.collapsed = b.collapsed
}

func (b *borderIndex) erase(pt geom.CellPoint, width int) {
	if len(b.slots) == 0 || width == 0 {
		return
	}
	start := b.index(pt)
	for _, slot := range b.slots[start : start+width] {
		if slot != 0 {
			b.entries[slot-1].BorderStyle = BorderNone
		}
	}
}

func (b *borderIndex) neighbor(c *borderEntry, idx int) *borderEntry {
	slot := b.slots[idx]
	if slot == 0 {
		return nil
	}
	n := &b.entries[slot-1]
	if n.group != c.group || n.BorderStyle != c.BorderStyle || !colorsEqual(n.Fg, c.Fg) {
		return nil
	}
	if (!c.collapsed || !n.collapsed) && !colorsEqual(n.Bg, c.Bg) {
		return nil
	}
	return n
}
