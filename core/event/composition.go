package event

import "github.com/masterkeysrd/kite/core/composition"

const (
	// EventCompositionStart begins a provisional edit.
	EventCompositionStart EventType = "compositionstart"
	// EventCompositionUpdate replaces the entire provisional edit.
	EventCompositionUpdate EventType = "compositionupdate"
	// EventCompositionEnd commits or cancels the edit.
	EventCompositionEnd EventType = "compositionend"
)

// CompositionEvent carries preedit Data on update and committed Data on end.
// An empty end cancels the edit. Cursor is a UTF-8 byte offset into Data.
// CursorHidden reports that the input method asked for no visible caret.
type CompositionEvent struct {
	BaseEvent
	Data         string
	Cursor       int
	Clauses      []composition.Clause
	CursorHidden bool
}

var _ Event = (*CompositionEvent)(nil)

// NewCompositionEvent constructs a bubbling input method event.
func NewCompositionEvent(typ EventType, data string) *CompositionEvent {
	init := Init{Bubbles: true, Cancelable: typ == EventCompositionStart, Composed: true}

	return &CompositionEvent{
		BaseEvent: newBase(typ, init),
		Data:      data,
	}
}
