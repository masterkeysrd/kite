package style

// Visibility selects whether a box paints itself and accepts focus and
// pointer hits. A hidden box still takes part in layout, and a descendant may
// set VisibilityVisible to reappear. Visibility is inherited.
type Visibility uint8

const (
	// VisibilityVisible paints the box and lets it receive focus and hits.
	VisibilityVisible Visibility = iota
	// VisibilityHidden reserves the box's space but skips its own painting,
	// focus and hit testing. Descendants are still visited.
	VisibilityHidden
)

// String returns the CSS visibility keyword.
func (v Visibility) String() string {
	if v == VisibilityHidden {
		return "hidden"
	}

	return "visible"
}

// PointerEvents selects whether a box is a pointer hit-test target. It never
// affects keyboard focus. PointerEvents is inherited.
type PointerEvents uint8

const (
	// PointerEventsAuto lets the box be the target of pointer hits.
	PointerEventsAuto PointerEvents = iota
	// PointerEventsNone skips the box as a hit target. Hits fall through to
	// whatever is underneath, except for descendants that set
	// PointerEventsAuto.
	PointerEventsNone
)

// String returns the CSS pointer-events keyword.
func (p PointerEvents) String() string {
	if p == PointerEventsNone {
		return "none"
	}

	return "auto"
}

// UserSelect selects whether the user can select a box's text. It is not
// inherited; an unset box resolves its effective value from the nearest
// ancestor with a non-auto value.
type UserSelect uint8

const (
	// UserSelectAuto defers to the nearest ancestor with a non-auto value.
	UserSelectAuto UserSelect = iota
	// UserSelectNone makes the box's text unselectable.
	UserSelectNone
	// UserSelectText makes the box's text selectable, even under a
	// UserSelectNone ancestor.
	UserSelectText
	// UserSelectAll selects the whole box when the user clicks inside it.
	UserSelectAll
)

// String returns the CSS user-select keyword.
func (u UserSelect) String() string {
	switch u {
	case UserSelectNone:
		return "none"
	case UserSelectText:
		return "text"
	case UserSelectAll:
		return "all"
	default:
		return "auto"
	}
}
