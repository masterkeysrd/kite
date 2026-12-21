package animation

import "time"

// FrameScheduler is the minimal host frame-clock contract.
type FrameScheduler interface {
	RequestAnimationFrame(fn func(now time.Time)) (cancel func())
}
