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
