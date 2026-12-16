package backend

// Side selects the preferred edge of a popup anchor.
type Side uint8

const (
	// SideBottom opens below the anchor.
	SideBottom Side = iota
	// SideTop opens above the anchor.
	SideTop
	// SideRight opens to the right.
	SideRight
	// SideLeft opens to the left.
	SideLeft
)

// Alignment selects how a popup lines up along an anchor edge.
type Alignment uint8

const (
	// AlignStart aligns the left or top edges.
	AlignStart Alignment = iota
	// AlignCenter centers the popup on the edge.
	AlignCenter
	// AlignEnd aligns the right or bottom edges.
	AlignEnd
)

// Placement describes a preferred edge and alignment, defaulting to bottom-start.
type Placement struct {
	// Side selects the edge to try before flipping.
	Side Side
	// Align selects the position along that edge.
	Align Alignment
}

// PopupGrab selects the input policy of a child popup.
type PopupGrab uint8

const (
	// GrabAuto requests an explicit grab for a root level.
	GrabAuto PopupGrab = iota
	// GrabNone leaves input with the current owner.
	GrabNone
)
