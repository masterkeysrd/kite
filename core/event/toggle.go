package event

import "github.com/masterkeysrd/kite/core/dom"

const (
	// EventBeforeToggle fires on a popover before it opens or closes. It
	// is cancelable only while the popover is opening and does not bubble.
	EventBeforeToggle EventType = "beforetoggle"
	// EventToggle fires on a popover after it opened or closed. It does
	// not bubble and is not cancelable.
	EventToggle EventType = "toggle"
)

// ToggleState is the visibility state a [ToggleEvent] reports.
type ToggleState bool

const (
	// ToggleStateClosed is the hidden state and the zero value.
	ToggleStateClosed ToggleState = false
	// ToggleStateOpen is the showing state.
	ToggleStateOpen ToggleState = true
)

// String returns "closed" or "open".
func (s ToggleState) String() string {
	if s == ToggleStateOpen {
		return "open"
	}

	return "closed"
}

// ToggleEventInit configures [NewToggleEvent]. The zero value does not
// bubble, is not cancelable and reports a closed popover that stays closed.
type ToggleEventInit struct {
	Init
	// OldState is the state before the change.
	OldState ToggleState
	// NewState is the state after the change.
	NewState ToggleState
	// Source is the element that invoked the change, or nil.
	Source dom.Element
}

// ToggleEvent is the WHATWG HTML ToggleEvent. It reports a popover moving
// between closed and open.
type ToggleEvent struct {
	BaseEvent
	// OldState is the state before the change.
	OldState ToggleState
	// NewState is the state after the change.
	NewState ToggleState
	// Source is the element that invoked the change, or nil.
	Source dom.Element
}

var _ Event = (*ToggleEvent)(nil)

// NewToggleEvent creates an untrusted event of type typ. Unless init says
// otherwise it does not bubble and is not cancelable.
func NewToggleEvent(typ EventType, init ToggleEventInit) *ToggleEvent {
	return &ToggleEvent{
		BaseEvent: newBase(typ, init.Init),
		OldState:  init.OldState,
		NewState:  init.NewState,
		Source:    init.Source,
	}
}
