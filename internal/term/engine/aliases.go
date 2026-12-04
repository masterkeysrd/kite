package engine

import shared "github.com/masterkeysrd/kite/internal/engine"

// Clock is an alias for [shared.Clock].
type Clock = shared.Clock

// Timer is an alias for [shared.Timer].
type Timer = shared.Timer

// RealClock is an alias for [shared.RealClock].
func RealClock() Clock {
	return shared.RealClock()
}
