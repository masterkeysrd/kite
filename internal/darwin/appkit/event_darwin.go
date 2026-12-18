//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

// DoubleClickInterval returns the system interval in seconds, or zero if unavailable.
func DoubleClickInterval() float64 {
	if EnsureInitialized() != nil {
		return 0
	}

	return msgInterval(clsNSEvent, selDoubleClickInterval)
}

func NewApplicationDefinedEvent(location foundation.Point) Event {
	id := msgCreateEvent(clsNSEvent, selOtherEventWithTypeLocationModifierFlagsTimestampWindowNumberContextSubtypeData1Data2,
		EventTypeApplicationDefined, location, ModifierFlags(0), float64(0),
		0, objc.ID(0), int16(0), 0, 0,
	)
	return Event{id}
}
