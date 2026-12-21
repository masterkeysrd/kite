package mouse

// Button identifies which mouse button was involved in the event.
type Button uint8

const (
	// ButtonNone indicates no button (e.g. mouse move).
	ButtonNone Button = iota
	// ButtonLeft is the primary mouse button.
	ButtonLeft
	// ButtonMiddle is the middle mouse button.
	ButtonMiddle
	// ButtonRight is the right mouse button.
	ButtonRight
)

// Buttons is the W3C bitmask of mouse buttons currently held down.
type Buttons uint16

const (
	// ButtonsPrimary is the primary (usually left) mouse button bit.
	ButtonsPrimary Buttons = 1 << iota
	// ButtonsSecondary is the secondary (usually right) mouse button bit.
	ButtonsSecondary
	// ButtonsAuxiliary is the auxiliary (usually middle) mouse button bit.
	ButtonsAuxiliary
	// ButtonsBack is the fourth (browser back) mouse button bit.
	ButtonsBack
	// ButtonsForward is the fifth (browser forward) mouse button bit.
	ButtonsForward
)

// Has reports whether every button in mask is pressed.
func (b Buttons) Has(mask Buttons) bool { return b&mask == mask }

// Mask returns the [Buttons] bit corresponding to b, or 0 for [ButtonNone].
func (b Button) Mask() Buttons {
	switch b {
	case ButtonLeft:
		return ButtonsPrimary
	case ButtonRight:
		return ButtonsSecondary
	case ButtonMiddle:
		return ButtonsAuxiliary
	}

	return 0
}

// Action distinguishes button changes from motion and scrolling.
// Its zero value is a press, including in button-only input samples.
type Action uint8

const (
	// ActionDown reports a button press.
	ActionDown Action = iota
	// ActionUp reports a button release.
	ActionUp
	// ActionMove reports motion, including a drag with a held button.
	ActionMove
	// ActionWheel reports scrolling, even when accumulated deltas cancel.
	ActionWheel
)
