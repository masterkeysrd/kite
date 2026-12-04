package layout

import (
	"github.com/masterkeysrd/kite/style"
)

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
	childStyle := child.Style()
	childMargin := edges(childStyle.Margin)

	childAvailWidth := max(0, containerSpace.Width-childMargin.Left-childMargin.Right)
	childAvailHeight := max(0, containerSpace.Height-childMargin.Top-childMargin.Bottom)

	space := ConstraintSpace{
		AvailableSize:   Size{Width: childAvailWidth, Height: childAvailHeight},
		ContainingSpace: containingSpace,
		ContainerSpace:  containerSpace,
	}

	// Resolve inline (width) size.
	switch childStyle.Width.Kind() {
	case style.KindCells:
		space.IsFixedInlineSize = true
		space.AvailableSize.Width = Unit(childStyle.Width.CellsValue())
	case style.KindPercent:
		// Percentage widths resolve against the parent's content-box (containerSpace).
		// In CSS, the "containing block" for percentage resolution is the parent's
		// content area — not its border-box. Using the border-box would cause
		// width:100% children to overflow past the parent's border/padding.
		space.IsFixedInlineSize = true
		space.AvailableSize.Width = containerSpace.Width.Percent(childStyle.Width.PercentValue())
	case style.KindAuto:
		// Tables shrink-wrap; all other block-level elements stretch to fill.
		if childStyle.Display != style.DisplayTable {
			space.IsFixedInlineSize = true
			space.AvailableSize.Width = childAvailWidth
		}
	case style.KindMaxContent:
		// Do NOT set IsFixedInlineSize — the child's own algorithm calls
		// ComputeMinMaxSizes and uses the unconstrained max-content width.
	}

	// Resolve block (height) size.
	switch childStyle.Height.Kind() {
	case style.KindCells:
		space.IsFixedBlockSize = true
		space.AvailableSize.Height = Unit(childStyle.Height.CellsValue())
	case style.KindPercent:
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

// ClampWidth clamps the width according to the node's style min/max constraints.
func ClampWidth(node Node, width Unit, parentSpace ConstraintSpace) Unit {
	comp := node.Style()
	if comp == nil {
		return width
	}
	// Clamp MinWidth
	if comp.MinWidth.Kind() == style.KindCells {
		width = max(width, Unit(comp.MinWidth.CellsValue()))
	} else if comp.MinWidth.Kind() == style.KindPercent {
		ref := parentSpace.ContainerSpace.Width
		width = max(width, ref.RoundedPercent(comp.MinWidth.PercentValue()))
	}
	// Clamp MaxWidth
	if comp.MaxWidth.Kind() == style.KindCells {
		width = min(width, Unit(comp.MaxWidth.CellsValue()))
	} else if comp.MaxWidth.Kind() == style.KindPercent {
		ref := parentSpace.ContainerSpace.Width
		width = min(width, ref.RoundedPercent(comp.MaxWidth.PercentValue()))
	}
	return width
}

// ClampHeight clamps the height according to the node's style min/max constraints.
func ClampHeight(node Node, height Unit, parentSpace ConstraintSpace) Unit {
	comp := node.Style()
	if comp == nil {
		return height
	}
	// Clamp MinHeight
	if comp.MinHeight.Kind() == style.KindCells {
		height = max(height, Unit(comp.MinHeight.CellsValue()))
	} else if comp.MinHeight.Kind() == style.KindPercent && parentSpace.ContainerSpace.Height < InfiniteBlockSize {
		ref := parentSpace.ContainerSpace.Height
		height = max(height, ref.RoundedPercent(comp.MinHeight.PercentValue()))
	}
	// Clamp MaxHeight
	if comp.MaxHeight.Kind() == style.KindCells {
		height = min(height, Unit(comp.MaxHeight.CellsValue()))
	} else if comp.MaxHeight.Kind() == style.KindPercent && parentSpace.ContainerSpace.Height < InfiniteBlockSize {
		ref := parentSpace.ContainerSpace.Height
		height = min(height, ref.RoundedPercent(comp.MaxHeight.PercentValue()))
	}
	return height
}
