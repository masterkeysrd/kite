package event

import internaldom "github.com/masterkeysrd/kite/internal/dom"

// BaseEvent provides Type, Context, Target, CurrentTarget,
// Phase, Bubbles, StopPropagation, PropagationStopped, PreventDefault and
// DefaultPrevented. Embed it in a typed event and initialize it with *New.
type BaseEvent = internaldom.BaseEvent

// Init configures a program-created event. The zero value does not bubble.
type Init struct {
	// Bubbles delivers the event to ancestors after the target.
	Bubbles bool
	// Cancelable allows listeners to prevent the default action.
	Cancelable bool
	// Composed allows the event to cross a private control boundary.
	Composed bool
}

// CustomEvent carries a program-defined payload.
type CustomEvent struct {
	BaseEvent
	// Detail holds the value supplied to NewCustom.
	Detail any
}

var _ Event = (*CustomEvent)(nil)

// New creates an event with no payload. DispatchEvent assigns its target.
func New(typ EventType, init Init) *BaseEvent {
	base := newBase(typ, init)

	return &base
}

// NewCustom creates an event carrying detail without copying the payload.
func NewCustom(typ EventType, detail any, init Init) *CustomEvent {
	return &CustomEvent{BaseEvent: newBase(typ, init), Detail: detail}
}

func newBase(typ EventType, init Init) BaseEvent {
	return internaldom.NewEvent(typ, internaldom.EventInit{
		Bubbles:     init.Bubbles,
		Cancelable:  init.Cancelable,
		Composed:    init.Composed,
		Interaction: isInteractionEvent(typ),
	})
}

func isInteractionEvent(typ EventType) bool {
	switch typ {
	case EventClick,
		EventMouseDown,
		EventMouseUp,
		EventMouseMove,
		EventDrag,
		EventWheel,
		EventKeyDown,
		EventKeyUp,
		EventDblClick,
		EventAuxClick,
		EventContextMenu:
		return true
	default:
		return false
	}
}
