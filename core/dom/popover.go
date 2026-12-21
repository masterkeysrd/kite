package dom

// PopoverMode is the value of an element's popover attribute.
type PopoverMode uint8

const (
	// PopoverNone marks an element that is not a popover. It is the zero
	// value and means the popover attribute is absent.
	PopoverNone PopoverMode = iota
	// PopoverAuto is a popover that light-dismisses: Escape, a press
	// outside it and opening an unrelated auto popover all close it.
	PopoverAuto
	// PopoverManual is a popover that only script closes.
	PopoverManual
)

// String returns the attribute keyword: "none", "auto" or "manual".
func (m PopoverMode) String() string {
	switch m {
	case PopoverAuto:
		return "auto"
	case PopoverManual:
		return "manual"
	default:
		return "none"
	}
}

// ToggleForce selects how TogglePopover decides the next state.
type ToggleForce uint8

const (
	// ToggleForceAuto flips the current state. It is the zero value.
	ToggleForceAuto ToggleForce = iota
	// ToggleForceOpen shows the popover if it is hidden.
	ToggleForceOpen
	// ToggleForceClose hides the popover if it is showing.
	ToggleForceClose
)

// PopoverOptions configures Element.ShowPopover.
type PopoverOptions struct {
	// Source is the element that invokes the popover, such as the button
	// that opens it. It anchors implicit positioning and nests the popover
	// under any open auto popover that contains it. Nil means no invoker.
	Source Element
}

// TogglePopoverOptions configures Element.TogglePopover.
type TogglePopoverOptions struct {
	// Force picks the target state instead of flipping the current one.
	Force ToggleForce
	// Source is the element that invokes the popover. See
	// [PopoverOptions.Source].
	Source Element
}
