//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewApplicationDefinedEvent(location foundation.Point) Event {
	id := msgCreateEvent(clsNSEvent, selOtherEventWithTypeLocationModifierFlagsTimestampWindowNumberContextSubtypeData1Data2,
		EventTypeApplicationDefined, location, ModifierFlags(0), float64(0),
		0, objc.ID(0), int16(0), 0, 0,
	)
	return Event{id}
}
