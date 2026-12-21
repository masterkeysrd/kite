package event

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
)

const (
	// EventPointerOver bubbles when a pointer enters the hit-test boundary
	// of an element or one of its descendants.
	EventPointerOver EventType = "pointerover"
	// EventPointerEnter fires without bubbling on each element a pointer
	// enters.
	EventPointerEnter EventType = "pointerenter"
	// EventPointerDown bubbles when a pointer becomes active. Preventing it
	// suppresses the compatibility mouse events until the pointer is lifted.
	EventPointerDown EventType = "pointerdown"
	// EventPointerMove bubbles when a pointer changes position or state.
	EventPointerMove EventType = "pointermove"
	// EventPointerUp bubbles when a pointer stops being active.
	EventPointerUp EventType = "pointerup"
	// EventPointerCancel bubbles when the host abandons a pointer, such as
	// when the platform takes over the gesture. It is not cancelable.
	EventPointerCancel EventType = "pointercancel"
	// EventPointerOut bubbles when a pointer leaves an element's hit-test
	// boundary or one of its descendants.
	EventPointerOut EventType = "pointerout"
	// EventPointerLeave fires without bubbling on each element a pointer
	// leaves.
	EventPointerLeave EventType = "pointerleave"
	// EventGotPointerCapture bubbles after an element captures a pointer.
	EventGotPointerCapture EventType = "gotpointercapture"
	// EventLostPointerCapture bubbles after an element loses a pointer
	// capture.
	EventLostPointerCapture EventType = "lostpointercapture"
)

// PointerType names the kind of device behind a pointer.
type PointerType string

const (
	// PointerMouse is a mouse or any device that emulates one.
	PointerMouse PointerType = "mouse"
	// PointerPen is a stylus.
	PointerPen PointerType = "pen"
	// PointerTouch is a finger on a touch surface.
	PointerTouch PointerType = "touch"
)

// defaultPointerExtent is the contact width and height of a pointer that
// reports none, in the port's logical units.
const defaultPointerExtent float32 = 1

// PointerEventInit configures a PointerEvent created by a program. The zero
// value does not bubble, is not cancelable and is not composed, and its
// contact geometry is one unit wide and tall, matching the W3C dictionary.
type PointerEventInit struct {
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
	// PointerID identifies the pointer. Zero is a valid identifier.
	PointerID int32
	// Width is the contact width. Zero means one.
	Width float32
	// Height is the contact height. Zero means one.
	Height float32
	// Pressure is the normalized pressure from 0 to 1.
	Pressure float32
	// TangentialPressure is the normalized barrel pressure from -1 to 1.
	TangentialPressure float32
	// TiltX is the plane angle between the Y-Z plane and the pen axis in
	// degrees, from -90 to 90.
	TiltX int32
	// TiltY is the plane angle between the X-Z plane and the pen axis in
	// degrees, from -90 to 90.
	TiltY int32
	// Twist is the clockwise rotation of the pen in degrees, from 0 to 359.
	Twist int32
	// PointerType is the kind of device that produced the pointer.
	PointerType PointerType
	// IsPrimary marks the primary pointer of its type.
	IsPrimary bool
}

// PointerEvent reports pointer activity from a mouse, pen or touch contact.
// Hosts dispatch each pointer event before its compatibility mouse event.
type PointerEvent struct {
	MouseEvent
	// PointerID identifies the pointer.
	PointerID int32
	// Width is the contact width.
	Width float32
	// Height is the contact height.
	Height float32
	// Pressure is the normalized pressure from 0 to 1.
	Pressure float32
	// TangentialPressure is the normalized barrel pressure from -1 to 1.
	TangentialPressure float32
	// TiltX is the plane angle between the Y-Z plane and the pen axis.
	TiltX int32
	// TiltY is the plane angle between the X-Z plane and the pen axis.
	TiltY int32
	// Twist is the clockwise rotation of the pen in degrees.
	Twist int32
	// PointerType is the kind of device that produced the pointer.
	PointerType PointerType
	// IsPrimary marks the primary pointer of its type.
	IsPrimary bool
}

var _ Event = (*PointerEvent)(nil)

// NewPointerEvent creates a PointerEvent of type typ. DispatchEvent assigns
// its target.
func NewPointerEvent(typ EventType, init PointerEventInit) *PointerEvent {
	width, height := init.Width, init.Height
	if width == 0 {
		width = defaultPointerExtent
	}
	if height == 0 {
		height = defaultPointerExtent
	}

	base := newBase(typ, Init{
		Bubbles:    init.Bubbles,
		Cancelable: init.Cancelable,
		Composed:   init.Composed,
	})

	return &PointerEvent{
		MouseEvent: MouseEvent{
			BaseEvent:     base,
			Client:        init.Client,
			Screen:        init.Screen,
			Buttons:       init.Buttons,
			RelatedTarget: init.RelatedTarget,
			Button:        init.Button,
			Mods:          init.Mod,
		},
		PointerID:          init.PointerID,
		Width:              width,
		Height:             height,
		Pressure:           init.Pressure,
		TangentialPressure: init.TangentialPressure,
		TiltX:              init.TiltX,
		TiltY:              init.TiltY,
		Twist:              init.Twist,
		PointerType:        init.PointerType,
		IsPrimary:          init.IsPrimary,
	}
}
