package runtime

import "github.com/masterkeysrd/kite/internal/engine"

// Clock is an alias for [engine.Clock].
type Clock = engine.Clock

// Timer is an alias for [engine.Timer].
type Timer = engine.Timer

// RealClock is an alias for [engine.RealClock].
func RealClock() Clock {
	return engine.RealClock()
}
