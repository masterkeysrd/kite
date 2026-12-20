package dom

import (
	"context"
	"time"
)

// EventType identifies an event by name and can be used on any loop.
type EventType string

// EventPhase identifies a dispatch step. Phase values are independent of any loop.
type EventPhase uint8

const (
	// PhaseNone is the initial phase before dispatch.
	PhaseNone EventPhase = iota
	// PhaseCapture visits ancestors from the root down.
	PhaseCapture
	// PhaseTarget visits the dispatch target.
	PhaseTarget
	// PhaseBubble visits ancestors from the target back to the root.
	PhaseBubble
)

// Event is delivered synchronously on the owning loop. Only its context is
// safe to share with other goroutines.
type Event interface {
	// Type returns the name used to select listeners on the dispatch loop.
	Type() EventType
	// Context returns the dispatching loop's task context, cancelled when the
	// host or application stops. Without a loop it returns context.Background().
	Context() context.Context
	// Target returns the visible target on the dispatch loop. A private control
	// subtree reports its host to outside listeners. Overlays keep their target.
	Target() EventTarget
	// CurrentTarget identifies whose listener is running on the dispatch loop.
	CurrentTarget() EventTarget
	// Phase returns the current phase on the dispatch loop.
	Phase() EventPhase
	// Bubbles reports whether the dispatch loop visits ancestors after the target.
	Bubbles() bool
	// Cancelable reports whether PreventDefault can cancel the default action.
	Cancelable() bool
	// Composed reports whether the event can leave a private control subtree.
	Composed() bool
	// ComposedPath returns the visible path from target to outermost receiver.
	// It excludes closed subtrees hidden from the caller and is empty outside
	// dispatch. Changing the returned slice does not affect delivery.
	ComposedPath() []EventTarget
	// IsTrusted distinguishes runtime notifications from author dispatches.
	IsTrusted() bool
	// TimeStamp returns the creation time relative to Kite's event clock.
	TimeStamp() time.Duration
	// StopPropagation stops delivery to other targets after this target finishes.
	StopPropagation()
	// StopImmediatePropagation also skips remaining listeners on this target.
	StopImmediatePropagation()
	// PropagationStopped reports whether delivery stopped on the dispatch loop.
	PropagationStopped() bool
	// PreventDefault suppresses a cancelable default without stopping delivery.
	// It has no effect in a passive listener or its checkpoint microtasks.
	PreventDefault()
	// DefaultPrevented reports whether the dispatch loop will skip the default.
	DefaultPrevented() bool
}

// EventTarget receives events synchronously. Other packages may implement it.
// Nodes, hosts and applications share listener storage semantics with standalone
// objects such as [AbortSignal]. Use [Host.NewEventTarget] for a non-tree target.
type EventTarget interface {
	// AddEventListener registers fn on the owning loop and returns a subscription
	// that removes this registration independently of other listeners.
	AddEventListener(typ EventType, fn Listener, opts ...ListenerOption) Subscription
	// DispatchEvent walks the target's path synchronously. It returns false
	// if the default was prevented or the event was already in flight.
	DispatchEvent(ev Event) bool
}

// Listener handles an event on the target's owning loop.
type Listener func(Event)

// Subscription represents one registration on the target's owning loop.
type Subscription interface {
	// Cancel removes the listener on its owning loop. Repeated calls have no effect.
	Cancel()
}

// DefaultActionHandler runs the target's default on its loop after propagation.
type DefaultActionHandler interface {
	// HandleDefaultAction runs on the owning loop unless the default was prevented.
	HandleDefaultAction(e Event)
}

// ListenerOptions configures a registration on the target's owning loop.
// By default a listener runs on every matching event outside capture and may
// prevent the default.
type ListenerOptions struct {
	// Capture selects capture instead of bubble listeners.
	Capture bool
	// Once removes the listener before its first invocation.
	Once bool
	// Passive makes PreventDefault a no-op through the listener's microtask checkpoint.
	Passive bool
	// Signal cancels this registration on abort, or skips it if already aborted.
	Signal AbortSignal
}

// WithSignal ties the registration to sig. A nil signal leaves the
// registration independent. Cancel detaches it early.
func WithSignal(sig AbortSignal) ListenerOption {
	return func(o *ListenerOptions) { o.Signal = sig }
}

// RemoveEventListener removes exactly the registration returned by
// AddEventListener, without comparing Go functions. A nil handle is ignored.
func RemoveEventListener(sub Subscription) {
	if sub != nil {
		sub.Cancel()
	}
}

// ListenerOption configures a listener before registration on the owning loop.
type ListenerOption func(*ListenerOptions)

// Capture registers a capture listener.
func Capture() ListenerOption {
	return func(o *ListenerOptions) { o.Capture = true }
}

// Once registers a listener that runs at most once.
func Once() ListenerOption {
	return func(o *ListenerOptions) {
		o.Once = true
	}
}

// Passive disables PreventDefault in the listener and its checkpoint microtasks.
func Passive() ListenerOption {
	return func(o *ListenerOptions) { o.Passive = true }
}
