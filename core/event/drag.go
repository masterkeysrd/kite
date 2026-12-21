package event

import (
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
)

const (
	// EventDragStart bubbles on the source element when the user starts
	// dragging it. Preventing it cancels the drag.
	EventDragStart EventType = "dragstart"
	// EventDrag bubbles on the source element repeatedly while the user
	// drags it. Preventing it cancels the drag.
	EventDrag EventType = "drag"
	// EventDragEnter bubbles on an element the drag enters.
	EventDragEnter EventType = "dragenter"
	// EventDragOver bubbles repeatedly on the element under the drag.
	// Preventing it marks the element as a valid drop target.
	EventDragOver EventType = "dragover"
	// EventDragLeave bubbles on an element the drag leaves.
	EventDragLeave EventType = "dragleave"
	// EventDrop bubbles on the drop target when the user releases the drag
	// over a valid target.
	EventDrop EventType = "drop"
	// EventDragEnd bubbles on the source element when the drag finishes,
	// whether or not it dropped.
	EventDragEnd EventType = "dragend"
)

// DragEventInit configures [NewDragEvent]. The zero value is a
// non-bubbling, non-cancelable, non-composed event with a new read-write
// DataTransfer, like the W3C dictionary defaults.
type DragEventInit struct {
	// Bubbles delivers the event to ancestors after the target.
	Bubbles bool
	// Cancelable allows listeners to prevent the default action.
	Cancelable bool
	// Composed allows the event to cross a private control boundary.
	Composed bool
	// Screen holds screen coordinates.
	Screen geom.Point
	// Client holds viewport coordinates.
	Client geom.Point
	// Button is the button whose change produced the event.
	Button mouse.Button
	// Buttons is the pressed-button bitmask (ButtonsPrimary, ButtonsSecondary, ...).
	Buttons MouseButtons
	// Mod holds the active modifier keys.
	Mod key.Mod
	// RelatedTarget is the opposite endpoint of a boundary transition.
	RelatedTarget EventTarget
	// DataTransfer is the event's data. A nil value becomes a new empty
	// read-write DataTransfer.
	DataTransfer *datatransfer.DataTransfer
}

// DragEvent is the HTML DragEvent. Events that author code constructs are
// untrusted and never start, move or finish a drag.
type DragEvent struct {
	MouseEvent
	dataTransfer *datatransfer.DataTransfer
}

var _ Event = (*DragEvent)(nil)

// NewDragEvent creates an untrusted DragEvent of type typ. DispatchEvent
// assigns its target.
func NewDragEvent(typ EventType, init DragEventInit) *DragEvent {
	data := init.DataTransfer
	if data == nil {
		data = datatransfer.New()
	}

	return &DragEvent{
		MouseEvent: MouseEvent{
			BaseEvent: newBase(typ, Init{
				Bubbles:    init.Bubbles,
				Cancelable: init.Cancelable,
				Composed:   init.Composed,
			}),
			Client:        init.Client,
			Screen:        init.Screen,
			Buttons:       init.Buttons,
			RelatedTarget: init.RelatedTarget,
			Button:        init.Button,
			Mods:          init.Mod,
		},
		dataTransfer: data,
	}
}

// DataTransfer returns the event's DataTransfer. During a user drag its
// mode follows the WHATWG drag data store: read-write in dragstart,
// protected in drag, dragenter, dragover, dragleave and dragend, read-only
// in drop, and disabled once dispatch has finished.
func (e *DragEvent) DataTransfer() *datatransfer.DataTransfer {
	return e.dataTransfer
}
