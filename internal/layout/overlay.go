package layout

import (
	"github.com/masterkeysrd/kite/core/geom"
)

// OverlayAlgorithm implements anchored positioning and smart flipping for overlays.
type OverlayAlgorithm struct{}

func (a *OverlayAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	defer ctx.Begin("Layout(Overlay)")()
	// 1. Measure content first (shrink-wrap)
	// Overlays typically shrink-wrap their content unless they have fixed sizes.
	contentSpace := ConstraintSpace{
		AvailableSize:   space.AvailableSize,
		ContainingSpace: space.ContainingSpace,
		ContainerSpace:  space.ContainerSpace,
	}
	if node.LayoutStyle().Width.Kind() == KindAuto || node.LayoutStyle().Width.Kind() == KindContent {
		contentSpace.IsFixedInlineSize = false
	} else {
		contentSpace.IsFixedInlineSize = space.IsFixedInlineSize
	}

	// We use BlockAlgorithm for the content of the overlay itself (it acts as a BFC).
	frag := blockAlgo.Layout(ctx, node, contentSpace)
	if ctx != nil && ctx.probing {
		return frag
	}

	// 2. Determine physical position
	lever, ok := node.(OverlayLever)
	if !ok {
		// If not an OverlayLever, just return the fragment at (0,0)
		return frag
	}

	placement := lever.Placement()
	flip := lever.Flip()

	// Default position
	var x, y Unit

	anchorPosition := node.LayoutStyle().Anchor

	if anchor, ok := lever.AnchorBounds(); ok && anchorPosition.Area != PositionAreaAuto {
		pos := positionByAnchorArea(anchor, frag.Size, anchorPosition, space.AvailableSize)
		x, y = pos.X, pos.Y
	} else if ok {
		x, y = a.calculatePosition(anchor, frag.Size, placement, flip, space.AvailableSize)
	} else {
		ls := node.LayoutStyle()
		x, y = ls.Margin.Left, ls.Margin.Top
	}
	node.SetOffset(Pt(x, y))

	return frag
}

func (a *OverlayAlgorithm) calculatePosition(anchor Rect, size Size, placement geom.Placement, flip bool, availableSize Size) (Unit, Unit) {
	x, y := a.resolvePlacement(anchor, size, placement)

	if !flip {
		return x, y
	}
	// Check if it overflows viewport
	overflows := x < 0 || y < 0 || x+size.Width > availableSize.Width ||
		y+size.Height > availableSize.Height

	if overflows {
		// Try opposite placement
		opposite := a.oppositePlacement(placement)
		nx, ny := a.resolvePlacement(anchor, size, opposite)

		// Check if opposite also overflows
		nOverflows := nx < 0 || ny < 0 || nx+size.Width > availableSize.Width ||
			ny+size.Height > availableSize.Height

		if !nOverflows {
			return nx, ny
		}

		// If both overflow, we default to the side with the most available space.
		topSpace := anchor.Origin.Y
		bottomSpace := max(0, availableSize.Height-(anchor.Origin.Y+anchor.Size.Height))
		leftSpace := anchor.Origin.X
		rightSpace := max(0, availableSize.Width-(anchor.Origin.X+anchor.Size.Width))

		switch placement {
		case geom.PlacementTop, geom.PlacementBottom:
			if topSpace >= bottomSpace {
				return a.resolvePlacement(anchor, size, geom.PlacementTop)
			}

			return a.resolvePlacement(anchor, size, geom.PlacementBottom)
		case geom.PlacementLeft, geom.PlacementRight:
			if leftSpace >= rightSpace {
				return a.resolvePlacement(anchor, size, geom.PlacementLeft)
			}

			return a.resolvePlacement(anchor, size, geom.PlacementRight)
		}
	}

	return x, y
}

func (a *OverlayAlgorithm) resolvePlacement(anchor Rect, size Size, placement geom.Placement) (Unit, Unit) {
	switch placement {
	case geom.PlacementTop:
		return anchor.Origin.X, anchor.Origin.Y - size.Height
	case geom.PlacementBottom:
		return anchor.Origin.X, anchor.Origin.Y + anchor.Size.Height
	case geom.PlacementLeft:
		return anchor.Origin.X - size.Width, anchor.Origin.Y
	case geom.PlacementRight:
		return anchor.Origin.X + anchor.Size.Width, anchor.Origin.Y
	default:
		return anchor.Origin.X, anchor.Origin.Y
	}
}

func (a *OverlayAlgorithm) oppositePlacement(p geom.Placement) geom.Placement {
	switch p {
	case geom.PlacementTop:
		return geom.PlacementBottom
	case geom.PlacementBottom:
		return geom.PlacementTop
	case geom.PlacementLeft:
		return geom.PlacementRight
	case geom.PlacementRight:
		return geom.PlacementLeft
	default:
		return p
	}
}

func (a *OverlayAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	return blockAlgo.ComputeMinMaxSizes(ctx, node)
}
