package layout

// defaultAnchorPosition places an overlay below its anchor and flips it above
// when it would overflow, for overlays whose style sets no position area.
var defaultAnchorPosition = NewAnchorPosition(PositionAreaBottomStart, AnchorFallbackFlipBlock)

// OverlayAlgorithm implements anchored positioning and smart flipping for overlays.
type OverlayAlgorithm struct{}

func (a *OverlayAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	defer ctx.Begin("Layout(Overlay)")()

	style := node.LayoutStyle()

	// Overlays shrink-wrap their content unless they have fixed sizes.
	contentSpace := ConstraintSpace{
		AvailableSize:   space.AvailableSize,
		ContainingSpace: space.ContainingSpace,
		ContainerSpace:  space.ContainerSpace,
	}
	if kind := style.Width.Kind(); kind != KindAuto && kind != KindContent {
		contentSpace.IsFixedInlineSize = space.IsFixedInlineSize
	}

	frag := layoutByDisplay(ctx, node, contentSpace)
	if ctx != nil && ctx.probing {
		return frag
	}

	lever, ok := node.(OverlayLever)
	if !ok {
		return frag
	}

	anchor, hasAnchor := lever.AnchorBounds()
	if !hasAnchor {
		node.SetOffset(Pt(style.Margin.Left, style.Margin.Top))

		return frag
	}

	position := style.Anchor
	if position.Area == PositionAreaAuto {
		position = defaultAnchorPosition
	}

	pos := positionByAnchorArea(anchor, frag.Size, position, space.AvailableSize)
	node.SetOffset(Pt(pos.X, pos.Y))

	return frag
}

func (a *OverlayAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	return algorithmForDisplay(node.LayoutStyle().Display).ComputeMinMaxSizes(ctx, node)
}

// layoutByDisplay lays node out with the algorithm its own display selects,
// so an overlay can be a flex, grid, table or list container.
func layoutByDisplay(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	return algorithmForDisplay(node.LayoutStyle().Display).Layout(ctx, node, space)
}
