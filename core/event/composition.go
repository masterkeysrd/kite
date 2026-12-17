package event

const (
	// EventCompositionStart begins a provisional edit.
	EventCompositionStart EventType = "compositionstart"
	// EventCompositionUpdate replaces the entire provisional edit.
	EventCompositionUpdate EventType = "compositionupdate"
	// EventCompositionEnd commits or cancels the edit.
	EventCompositionEnd EventType = "compositionend"
)

// ClauseKind identifies the conversion state of a preedit segment.
type ClauseKind uint8

const (
	// ClauseRaw is unconverted input.
	ClauseRaw ClauseKind = iota
	// ClauseConverted is converted but not selected.
	ClauseConverted
	// ClauseTarget is selected for conversion.
	ClauseTarget
)

// CompositionClause covers [Start, End) in UTF-8 bytes of preedit text.
type CompositionClause struct {
	Start, End int
	Kind       ClauseKind
}

// CompositionEvent carries preedit Data on update and committed Data on end.
// An empty end cancels the edit. Cursor is a UTF-8 byte offset into Data.
// CursorHidden reports that the input method asked for no visible caret.
type CompositionEvent struct {
	BaseEvent
	Data         string
	Cursor       int
	Clauses      []CompositionClause
	CursorHidden bool
}

var _ Event = (*CompositionEvent)(nil)

// NewCompositionEvent constructs a bubbling input method event.
func NewCompositionEvent(typ EventType, data string) *CompositionEvent {
	return &CompositionEvent{BaseEvent: BaseEvent{typ: typ, bubbles: true}, Data: data}
}
