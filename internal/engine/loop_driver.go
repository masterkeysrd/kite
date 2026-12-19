package engine

import (
	"time"

	"github.com/masterkeysrd/kite/internal/trace"
)

// InputHandler translates the native samples owned by one document loop.
type InputHandler[R any] interface {
	// Classify identifies an input stream without mutation on any goroutine.
	Classify(R) InputKey
	// Coalesce merges wheel samples on the loop without modifying the originals.
	Coalesce(InputKey, []R) R
	// Dispatch delivers one discrete or merged event synchronously on the loop.
	Dispatch(R)
	// Release returns an original sample after delivery on the loop.
	Release(R)
}

// FrameState describes a single scheduling decision on the document loop.
type FrameState struct {
	// Hidden suppresses rendering but permits tasks.
	Hidden bool
	// Paused suspends both input and rendering.
	Paused bool
	// Requested forces a frame even if the pipeline is clean.
	Requested bool
	// TokenRequired gates rendering on a native frame token.
	TokenRequired bool
}

// FrameDriver coordinates frame requests and rendering with the document loop.
type FrameDriver interface {
	// FrameState samples the host's scheduling state on the loop.
	FrameState() FrameState
	// Repaint marks the document dirty on the loop for a native repaint hint.
	Repaint()
	// AfterFrame finishes the render attempt on the loop, including on error.
	AfterFrame()
	// Tracer returns the active tracer on the loop, or nil when disabled.
	Tracer() *trace.Tracer
}

// FrameTime supplies the document's animation clock.
type FrameTime interface {
	// Now samples the callback timestamp on the document loop.
	Now() time.Time
}

// FramePacer schedules timed frame requests and throttles rendering.
type FramePacer interface {
	// Deadline returns the next timed request on the loop, or zero for none.
	Deadline() time.Time
	// FrameDelay returns the remaining wait on the loop, or zero if unpaced.
	FrameDelay() time.Duration
}

// FramePreparation brackets scroll notifications with host work.
type FramePreparation interface {
	// BeforeFrame consumes the request on the loop before scroll notifications.
	BeforeFrame()
	// Advance updates animations on the loop before frame callbacks.
	Advance()
}
