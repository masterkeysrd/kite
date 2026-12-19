package dom

import "context"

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

// Event is a notification delivered synchronously on the target's owning loop.
// Access the event on that loop. The context itself is safe across goroutines.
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
	// StopPropagation stops subsequent listeners on the dispatch loop.
	StopPropagation()
	// PropagationStopped reports whether delivery stopped on the dispatch loop.
	PropagationStopped() bool
	// PreventDefault suppresses the default action on the dispatch loop without
	// stopping propagation. It has no effect in a passive listener or in
	// microtasks run at that listener's checkpoint.
	PreventDefault()
	// DefaultPrevented reports whether the dispatch loop will skip the default.
	DefaultPrevented() bool
}

// EventTarget receives events on its owning loop. Other packages may implement it.
// Only Kite's nodes, hosts and application have Kite's internal listener storage.
// The dispatch walk treats targets without that storage as having no listeners.
type EventTarget interface {
	// AddEventListener registers fn on the owning loop and returns a subscription
	// that removes this registration independently of other listeners.
	AddEventListener(typ EventType, fn Listener, opts ...ListenerOption) Subscription
	// DispatchEvent walks the target's path synchronously in the calling task on
	// the owning loop. It returns false if the default was prevented.
	DispatchEvent(ev Event) bool
	// EventTarget returns the visible target on the owning loop: the host for
	// a UA shadow node, otherwise the object itself.
	EventTarget() EventTarget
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
