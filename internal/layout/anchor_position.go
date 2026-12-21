package layout

// maxAnchorCandidates is the preferred area plus every fallback step.
const maxAnchorCandidates = MaxAnchorFallbacks + 1

// anchorSide names the side of the anchor an area occupies.
type anchorSide uint8

const (
	anchorSideCenter anchorSide = iota
	anchorSideTop
	anchorSideBottom
	anchorSideLeft
	anchorSideRight
)

// anchorAlign names how an area aligns along the axis perpendicular to its
// side: start is top or left, end is bottom or right.
type anchorAlign uint8

const (
	anchorAlignStart anchorAlign = iota
	anchorAlignCenter
	anchorAlignEnd
)

// areaParts splits area into the side it occupies and its alignment.
func areaParts(area PositionArea) (anchorSide, anchorAlign) {
	switch area {
	case PositionAreaTopStart:
		return anchorSideTop, anchorAlignStart
	case PositionAreaTopCenter:
		return anchorSideTop, anchorAlignCenter
	case PositionAreaTopEnd:
		return anchorSideTop, anchorAlignEnd
	case PositionAreaBottomStart:
		return anchorSideBottom, anchorAlignStart
	case PositionAreaBottomCenter:
		return anchorSideBottom, anchorAlignCenter
	case PositionAreaBottomEnd:
		return anchorSideBottom, anchorAlignEnd
	case PositionAreaLeftStart:
		return anchorSideLeft, anchorAlignStart
	case PositionAreaLeftCenter:
		return anchorSideLeft, anchorAlignCenter
	case PositionAreaLeftEnd:
		return anchorSideLeft, anchorAlignEnd
	case PositionAreaRightStart:
		return anchorSideRight, anchorAlignStart
	case PositionAreaRightCenter:
		return anchorSideRight, anchorAlignCenter
	case PositionAreaRightEnd:
		return anchorSideRight, anchorAlignEnd
	default:
		return anchorSideCenter, anchorAlignCenter
	}
}

// areaFromParts is the inverse of areaParts.
func areaFromParts(side anchorSide, align anchorAlign) PositionArea {
	switch side {
	case anchorSideTop:
		return PositionAreaTopStart + PositionArea(align)
	case anchorSideBottom:
		return PositionAreaBottomStart + PositionArea(align)
	case anchorSideLeft:
		return PositionAreaLeftStart + PositionArea(align)
	case anchorSideRight:
		return PositionAreaRightStart + PositionArea(align)
	default:
		return PositionAreaCenter
	}
}

// flipAlign swaps start and end, leaving center unchanged.
func flipAlign(align anchorAlign) anchorAlign {
	switch align {
	case anchorAlignStart:
		return anchorAlignEnd
	case anchorAlignEnd:
		return anchorAlignStart
	default:
		return align
	}
}

// applyAnchorFallback returns the area a fallback step derives from the
// preferred area. FlipBlock mirrors vertically, FlipInline mirrors
// horizontally and FlipStart transposes the axes.
func applyAnchorFallback(area PositionArea, fallback AnchorFallback) PositionArea {
	side, align := areaParts(area)

	switch fallback {
	case AnchorFallbackFlipBlock:
		switch side {
		case anchorSideTop:
			side = anchorSideBottom
		case anchorSideBottom:
			side = anchorSideTop
		case anchorSideLeft, anchorSideRight:
			align = flipAlign(align)
		}
	case AnchorFallbackFlipInline:
		switch side {
		case anchorSideLeft:
			side = anchorSideRight
		case anchorSideRight:
			side = anchorSideLeft
		case anchorSideTop, anchorSideBottom:
			align = flipAlign(align)
		}
	case AnchorFallbackFlipStart:
		switch side {
		case anchorSideTop:
			side = anchorSideLeft
		case anchorSideBottom:
			side = anchorSideRight
		case anchorSideLeft:
			side = anchorSideTop
		case anchorSideRight:
			side = anchorSideBottom
		}
	}

	return areaFromParts(side, align)
}

// alignedOffset returns where a box of extent size starts along one axis so
// that it aligns with the anchor span [start, start+length).
func alignedOffset(start, length, size Unit, align anchorAlign) Unit {
	switch align {
	case anchorAlignStart:
		return start
	case anchorAlignEnd:
		return start + length - size
	default:
		return start + (length-size)/2
	}
}

// resolveAnchorArea returns the top-left corner of a box of the given size
// placed in area relative to anchor.
func resolveAnchorArea(anchor Rect, size Size, area PositionArea) Point {
	side, align := areaParts(area)
	origin := anchor.Origin
	extent := anchor.Size

	switch side {
	case anchorSideTop:
		return Pt(alignedOffset(origin.X, extent.Width, size.Width, align), origin.Y-size.Height)
	case anchorSideBottom:
		return Pt(alignedOffset(origin.X, extent.Width, size.Width, align), origin.Y+extent.Height)
	case anchorSideLeft:
		return Pt(origin.X-size.Width, alignedOffset(origin.Y, extent.Height, size.Height, align))
	case anchorSideRight:
		return Pt(origin.X+extent.Width, alignedOffset(origin.Y, extent.Height, size.Height, align))
	default:
		return Pt(
			alignedOffset(origin.X, extent.Width, size.Width, anchorAlignCenter),
			alignedOffset(origin.Y, extent.Height, size.Height, anchorAlignCenter),
		)
	}
}

// overlapLength returns how much of [start, start+length) lies in [0, limit).
func overlapLength(start, length, limit Unit) int64 {
	lo := max(int64(start), 0)
	hi := min(int64(start)+int64(length), int64(limit))

	return max(hi-lo, 0)
}

// visibleArea returns the area of the box that lies inside the viewport.
func visibleArea(pos Point, size, viewport Size) int64 {
	return overlapLength(pos.X, size.Width, viewport.Width) *
		overlapLength(pos.Y, size.Height, viewport.Height)
}

// fitsViewport reports whether the box lies entirely inside the viewport.
func fitsViewport(pos Point, size, viewport Size) bool {
	return pos.X >= 0 &&
		pos.Y >= 0 &&
		pos.X+size.Width <= viewport.Width &&
		pos.Y+size.Height <= viewport.Height
}

// clampToViewport shifts the box so it lies inside the viewport when it can.
func clampToViewport(pos Point, size, viewport Size) Point {
	pos.X = max(min(pos.X, viewport.Width-size.Width), 0)
	pos.Y = max(min(pos.Y, viewport.Height-size.Height), 0)

	return pos
}

// positionByAnchorArea places a box of the given size using the CSS anchor
// positioning model. It tries the preferred area, then each fallback in
// order, and returns the first position that fits the viewport. When none
// fits it picks the candidate with the largest visible area and clamps it
// into the viewport.
func positionByAnchorArea(
	anchor Rect,
	size Size,
	position AnchorPosition,
	viewport Size,
) Point {
	var candidates [maxAnchorCandidates]PositionArea

	candidates[0] = position.Area
	count := 1

	for i := range min(int(position.FallbackCount), MaxAnchorFallbacks) {
		fallback := position.FallbackAt(i)
		if fallback == AnchorFallbackNone {
			continue
		}

		candidates[count] = applyAnchorFallback(position.Area, fallback)
		count++
	}

	best := resolveAnchorArea(anchor, size, candidates[0])
	bestVisible := int64(-1)

	for _, area := range candidates[:count] {
		pos := resolveAnchorArea(anchor, size, area)
		if fitsViewport(pos, size, viewport) {
			return pos
		}

		if visible := visibleArea(pos, size, viewport); visible > bestVisible {
			best, bestVisible = pos, visible
		}
	}

	return clampToViewport(best, size, viewport)
}
