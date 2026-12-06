//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func EventFromID(id objc.ID) Event {
	return Event{id}
}

func NewApplicationDefinedEvent(location foundation.Point) Event {
	id := msgCreateEvent(clsNSEvent, selOtherEventWithTypeLocationModifierFlagsTimestampWindowNumberContextSubtypeData1Data2,
		EventTypeApplicationDefined, location, ModifierFlags(0), float64(0),
		0, objc.ID(0), int16(0), 0, 0,
	)
	return Event{id}
}

type Event struct{ id objc.ID }

func (e Event) IsNil() bool {
	return e.id == 0
}

func (e Event) ID() objc.ID {
	return e.id
}

func (e Event) LocationInWindow() foundation.Point {
	return msgEventPoint(e.id, selLocationInWindow)
}

func (e Event) ModifierFlags() ModifierFlags {
	return ModifierFlags(foundation.Send0(e.id, selModifierFlags))
}

func (e Event) KeyCode() uint16 {
	return uint16(foundation.Send0(e.id, selKeyCode))
}

func (e Event) IsRepeat() bool {
	return foundation.SendBool(e.id, selIsARepeat)
}

func (e Event) HasPreciseScrollingDeltas() bool {
	return foundation.SendBool(e.id, selHasPreciseScrollingDeltas)
}

func (e Event) ScrollingDeltaX() float64 {
	return msgDouble(e.id, selScrollingDeltaX)
}

func (e Event) ScrollingDeltaY() float64 {
	return msgDouble(e.id, selScrollingDeltaY)
}

func (e Event) Characters() string {
	return foundation.StringFromID(foundation.Send0(e.id, selCharacters)).GoString()
}

func (e Event) CharactersIgnoringModifiers() string {
	return foundation.StringFromID(foundation.Send0(e.id, selCharactersIgnoringModifiers)).GoString()
}
