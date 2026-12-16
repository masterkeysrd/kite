package shell

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// Offsets are the gaps placement leaves around an anchor.
type Offsets struct {
	// Gap separates a popup from its anchor.
	Gap float32
	// SubmenuOverlap overlaps the parent row.
	SubmenuOverlap float32
	// SubmenuLift aligns the first row with the parent row.
	SubmenuLift float32
}

// OffsetsFor derives placement offsets from a palette.
func OffsetsFor(pal Palette) Offsets {
	return Offsets{pal.PopupPad, pal.SubmenuOverlap, pal.PopupPad}
}

// MenuPlacement translates a menu preference into a popup placement on any loop.
func MenuPlacement(anchor geom.Rect, p Placement, off Offsets) backend.ChildPlacement {
	c := backend.ChildPlacement{Anchor: anchor, Offset: geom.Point{Y: off.Gap}}
	switch p {
	case PlaceRight:
		c.Placement.Side = backend.SideRight
		c.Offset = geom.Point{X: -off.SubmenuOverlap, Y: -off.SubmenuLift}
	case PlaceBelow:
		c.Placement.Align = backend.AlignCenter
	case PlaceBelowEnd:
		c.Placement.Align = backend.AlignEnd
	case PlaceAuto:
		if anchor.Size.Height <= 1 {
			c.Anchor.Size.Height = 0
			c.Offset.Y = 0
		}
	}
	return c
}

// Place returns the clamped origin of a managed menu.
func Place(anchor geom.Rect, size geom.Size, bounds geom.Rect, p Placement, off Offsets) geom.Point {
	c := MenuPlacement(anchor, p, off)
	c.Size = size
	return PlacePopup(c, bounds)
}

// PlacePopup positions a popup from any loop. It flips toward more space
// before clamping both axes to the available bounds.
func PlacePopup(c backend.ChildPlacement, bounds geom.Rect) geom.Point {
	x := axis{c.Anchor.Origin.X, c.Anchor.Size.Width, c.Size.Width, c.Offset.X}
	y := axis{c.Anchor.Origin.Y, c.Anchor.Size.Height, c.Size.Height, c.Offset.Y}
	at := c.Placement
	pt := geom.Point{}
	if at.Side == backend.SideLeft || at.Side == backend.SideRight {
		pt.X = x.edge(bounds.Origin.X, bounds.Size.Width, at.Side)
		pt.Y = y.align(at.Align)
	} else {
		pt.X = x.align(at.Align)
		pt.Y = y.edge(bounds.Origin.Y, bounds.Size.Height, at.Side)
	}
	maxX := bounds.Origin.X + bounds.Size.Width - c.Size.Width
	maxY := bounds.Origin.Y + bounds.Size.Height - c.Size.Height
	pt.X = max(bounds.Origin.X, min(pt.X, maxX))
	pt.Y = max(bounds.Origin.Y, min(pt.Y, maxY))
	return pt
}

type axis struct{ start, span, size, offset float32 }

func (a axis) align(align backend.Alignment) float32 {
	pos := a.start + a.offset
	switch align {
	case backend.AlignCenter:
		pos += (a.span - a.size) / 2
	case backend.AlignEnd:
		pos += a.span - a.size
	}
	return pos
}

func (a axis) edge(lo, extent float32, side backend.Side) float32 {
	before := a.start - a.size - a.offset
	after := a.start + a.span + a.offset
	left := before - lo
	right := lo + extent - after - a.size
	if side == backend.SideLeft || side == backend.SideTop {
		if left >= 0 || left >= right {
			return before
		}
	} else if right < 0 && left > right {
		return before
	}
	return after
}
