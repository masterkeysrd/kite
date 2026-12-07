package layout

// BuildChildSpace constructs a ConstraintSpace for a block-level child element.
//
// Parameters:
//   - child: the child layout node (for computed style access).
//   - containerSpace: the parent's content-box dimensions, pre-adjusted for the current
//     block offset so that Height reflects the remaining vertical space.
//   - containingSpace: the parent's border-box dimensions, used as the base for
//     KindPercent resolution (ADR-018).
//   - parentSpace: the parent's own ConstraintSpace (for IsFixedBlockSize and BreakToken).
//
// This function centralises the child constraint generation that was previously
// duplicated across BlockAlgorithm and ListAlgorithm (ADR-018).
func BuildChildSpace(child Node, containerSpace Size, containingSpace Size, parentSpace ConstraintSpace) ConstraintSpace {
	childStyle := child.LayoutStyle()
	childMargin := childStyle.Margin

	childAvailWidth := max(0, containerSpace.Width-childMargin.Left-childMargin.Right)
	childAvailHeight := max(0, containerSpace.Height-childMargin.Top-childMargin.Bottom)

	space := ConstraintSpace{
		AvailableSize:   Size{Width: childAvailWidth, Height: childAvailHeight},
		ContainingSpace: containingSpace,
		ContainerSpace:  containerSpace,
	}

	// Resolve inline (width) size.
	switch childStyle.Width.Kind() {
	case KindLength:
		space.IsFixedInlineSize = true
		space.AvailableSize.Width = childStyle.Width.LengthValue()
	case KindPercent:
		// Percentage widths resolve against the parent's content-box (containerSpace).
		// In CSS, the "containing block" for percentage resolution is the parent's
		// content area — not its border-box. Using the border-box would cause
		// width:100% children to overflow past the parent's border/padding.
		space.IsFixedInlineSize = true
		space.AvailableSize.Width = containerSpace.Width.Percent(childStyle.Width.PercentValue())
	case KindAuto:
		// Tables shrink-wrap; all other block-level elements stretch to fill.
		if childStyle.Display != DisplayTable {
			space.IsFixedInlineSize = true
			space.AvailableSize.Width = childAvailWidth
		}
	case KindMaxContent:
		// Do NOT set IsFixedInlineSize — the child's own algorithm calls
		// ComputeMinMaxSizes and uses the unconstrained max-content width.
	}

	// Resolve block (height) size.
	switch childStyle.Height.Kind() {
	case KindLength:
		space.IsFixedBlockSize = true
		space.AvailableSize.Height = childStyle.Height.LengthValue()
	case KindPercent:
		// Percentage heights resolve against the parent's content-box height, same
		// as percentage widths. Only defined when the parent has a fixed block size.
		if parentSpace.IsFixedBlockSize {
			space.IsFixedBlockSize = true
			space.AvailableSize.Height = containerSpace.Height.Percent(childStyle.Height.PercentValue())
		}
	}

	if parentSpace.BreakToken != nil {
		space.BreakToken = parentSpace.BreakToken
	}

	return space
}

// clampMinMaxWidth applies definite length MinWidth and MaxWidth constraints
// to an intrinsic MinMaxSizes result so shrink-wrapping ancestors (such as
// overlays or inline-blocks) size the container to at least MinWidth before
// laying out its children.
func clampMinMaxWidth(comp *Style, sizes MinMaxSizes) MinMaxSizes {
	if comp == nil {
		return sizes
	}
	if comp.MaxWidth.Kind() == KindLength {
		maxW := comp.MaxWidth.LengthValue()
		sizes.Min = min(sizes.Min, maxW)
		sizes.Max = min(sizes.Max, maxW)
	}
	if comp.MinWidth.Kind() == KindLength {
		minW := comp.MinWidth.LengthValue()
		sizes.Min = max(sizes.Min, minW)
		sizes.Max = max(sizes.Max, minW)
	}
	return sizes
}

// ClampWidth clamps the width according to the node's style min/max constraints.
func ClampWidth(node Node, width Unit, parentSpace ConstraintSpace) Unit {
	comp := node.LayoutStyle()
	if comp == nil {
		return width
	}
	// Clamp MinWidth
	if comp.MinWidth.Kind() == KindLength {
		width = max(width, comp.MinWidth.LengthValue())
	} else if comp.MinWidth.Kind() == KindPercent {
		ref := parentSpace.ContainerSpace.Width
		width = max(width, ref.RoundedPercent(comp.MinWidth.PercentValue()))
	}
	// Clamp MaxWidth
	if comp.MaxWidth.Kind() == KindLength {
		width = min(width, comp.MaxWidth.LengthValue())
	} else if comp.MaxWidth.Kind() == KindPercent {
		ref := parentSpace.ContainerSpace.Width
		width = min(width, ref.RoundedPercent(comp.MaxWidth.PercentValue()))
	}
	return width
}

// ClampHeight clamps the height according to the node's style min/max constraints.
func ClampHeight(node Node, height Unit, parentSpace ConstraintSpace) Unit {
	comp := node.LayoutStyle()
	if comp == nil {
		return height
	}
	// Clamp MinHeight
	if comp.MinHeight.Kind() == KindLength {
		height = max(height, comp.MinHeight.LengthValue())
	} else if comp.MinHeight.Kind() == KindPercent && parentSpace.ContainerSpace.Height < InfiniteBlockSize {
		ref := parentSpace.ContainerSpace.Height
		height = max(height, ref.RoundedPercent(comp.MinHeight.PercentValue()))
	}
	// Clamp MaxHeight
	if comp.MaxHeight.Kind() == KindLength {
		height = min(height, comp.MaxHeight.LengthValue())
	} else if comp.MaxHeight.Kind() == KindPercent && parentSpace.ContainerSpace.Height < InfiniteBlockSize {
		ref := parentSpace.ContainerSpace.Height
		height = min(height, ref.RoundedPercent(comp.MaxHeight.PercentValue()))
	}
	return height
}
