package event

import "github.com/masterkeysrd/kite/core/composition"

const (
	// EventCompositionStart begins an input method session. It is
	// cancelable: preventing it cancels the whole session.
	EventCompositionStart EventType = "compositionstart"
	// EventCompositionUpdate replaces the entire provisional edit.
	EventCompositionUpdate EventType = "compositionupdate"
	// EventCompositionEnd finishes the session after its text was committed
	// or discarded.
	EventCompositionEnd EventType = "compositionend"
)

// CompositionEventInit configures a CompositionEvent created by a program.
// The zero value does not bubble, is not cancelable and is not composed,
// matching the W3C UI Events dictionary.
type CompositionEventInit struct {
	// Bubbles delivers the event to ancestors after the target.
	Bubbles bool
	// Cancelable allows listeners to prevent the default action.
	Cancelable bool
	// Composed allows the event to cross a private control boundary.
	Composed bool
	// Detail is the UIEvent detail value.
	Detail int
	// Data is the selected text on compositionstart, the provisional preedit
	// on compositionupdate and the committed text on compositionend.
	Data string
}

// CompositionEvent reports one step of an input method session. Data is the
// selected text on start, the complete preedit on update and the committed
// text on end; an empty end means the session was canceled.
//
// Cursor, Clauses and CursorHidden are Kite extensions that describe how to
// draw the preedit. They are zero on events created by a program. Cursor is a
// UTF-8 byte offset into Data. CursorHidden reports that the input method
// asked for no visible caret.
type CompositionEvent struct {
	BaseEvent
	// Detail is the UIEvent detail value.
	Detail int
	// Data is the text the event carries.
	Data string
	// Cursor is the caret offset into Data (Kite extension).
	Cursor int
	// Clauses segments Data for underline drawing (Kite extension).
	Clauses []composition.Clause
	// CursorHidden asks the control not to draw its caret (Kite extension).
	CursorHidden bool
}

var _ Event = (*CompositionEvent)(nil)

// NewCompositionEvent creates a CompositionEvent of type typ. Without init
// the event does not bubble, is not cancelable and is not composed, matching
// the W3C constructor.
func NewCompositionEvent(typ EventType, init ...CompositionEventInit) *CompositionEvent {
	var cfg CompositionEventInit
	if len(init) > 0 {
		cfg = init[0]
	}

	return &CompositionEvent{
		BaseEvent: newBase(typ, Init{
			Bubbles:    cfg.Bubbles,
			Cancelable: cfg.Cancelable,
			Composed:   cfg.Composed,
		}),
		Detail: cfg.Detail,
		Data:   cfg.Data,
	}
}
