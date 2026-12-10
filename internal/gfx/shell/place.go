package shell

import "github.com/masterkeysrd/kite/core/geom"

// Offsets are the gaps placement leaves around an anchor. They come from the
// palette, never from literals at the call site.
type Offsets struct {
	// Gap separates a popup from the edge of its anchor on the main axis.
	Gap float32
	// SubmenuOverlap is how far a submenu overlaps its parent row.
	SubmenuOverlap float32
	// SubmenuLift raises a submenu so its first row lines up with the parent
	// row.
	SubmenuLift float32
}

// OffsetsFor derives placement offsets from a palette.
func OffsetsFor(pal Palette) Offsets {
	return Offsets{
		Gap:            pal.PopupPad,
		SubmenuOverlap: pal.SubmenuOverlap,
		SubmenuLift:    pal.PopupPad,
	}
}

// Place returns the top-left corner of a popup of the given size opened from
// anchor. When the preferred side does not fit inside bounds and the opposite
// side has more room, the popup flips; the result is then clamped so the popup
// stays inside bounds where it can.
func Place(
	anchor geom.Rect,
	size geom.Size,
	bounds geom.Rect,
	p Placement,
	off Offsets,
) geom.Point {
	var pt geom.Point
	left, top := anchor.Origin.X, anchor.Origin.Y
	right, bottom := left+anchor.Size.Width, top+anchor.Size.Height
	switch p {
	case PlaceRight:
		pt = geom.Point{X: right - off.SubmenuOverlap, Y: top - off.SubmenuLift}
		if pt.X+size.Width > bounds.Origin.X+bounds.Size.Width {
			flipped := left - size.Width + off.SubmenuOverlap
			if flipped >= bounds.Origin.X {
				pt.X = flipped
			}
		}
	case PlaceBelow:
		pt = geom.Point{X: left + (anchor.Size.Width-size.Width)/2, Y: bottom + off.Gap}
	case PlaceBelowEnd:
		pt = geom.Point{X: right - size.Width, Y: bottom + off.Gap}
	case PlaceBelowStart:
		pt = geom.Point{X: left, Y: bottom + off.Gap}
	default:
		pt = geom.Point{X: left, Y: top}
		if anchor.Size.Height > 1 {
			pt.Y = bottom + off.Gap
		}
	}
	if p != PlaceRight {
		pt.Y = flipVertical(pt.Y, top, bottom, size.Height, bounds, p, off)
	}
	return clamp(pt, size, bounds)
}

func flipVertical(
	y, top, bottom, height float32,
	bounds geom.Rect,
	p Placement,
	off Offsets,
) float32 {
	limit := bounds.Origin.Y + bounds.Size.Height
	if y+height <= limit {
		return y
	}
	gap := off.Gap
	if p == PlaceAuto && bottom-top <= 1 {
		gap = 0
	}
	above := top - gap - height
	spaceBelow := limit - y
	spaceAbove := top - bounds.Origin.Y
	if above >= bounds.Origin.Y || spaceAbove > spaceBelow {
		return above
	}
	return y
}

func clamp(pt geom.Point, size geom.Size, bounds geom.Rect) geom.Point {
	maxX := bounds.Origin.X + bounds.Size.Width - size.Width
	maxY := bounds.Origin.Y + bounds.Size.Height - size.Height
	pt.X = max(bounds.Origin.X, min(pt.X, maxX))
	pt.Y = max(bounds.Origin.Y, min(pt.Y, maxY))
	return pt
}
