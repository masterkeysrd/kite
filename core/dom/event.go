package dom

import "context"

// EventType identifies an event by name.
type EventType string

// EventPhase identifies the current step in a dispatch.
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
	// Type returns the name used to select listeners.
	Type() EventType
	// Context returns the dispatching loop's task context, cancelled when the
	// host or application stops. Without a loop it returns context.Background().
	Context() context.Context
	// Target returns the target visible at this step, retargeted across boundaries.
	Target() EventTarget
	// OriginalTarget returns the innermost dispatch target throughout propagation.
	OriginalTarget() EventTarget
	// CurrentTarget returns the target whose listener is running.
	CurrentTarget() EventTarget
	// Phase returns the current dispatch phase.
	Phase() EventPhase
	// Bubbles reports whether ancestors receive the event after the target.
	Bubbles() bool
	// StopPropagation stops delivery to subsequent listeners.
	StopPropagation()
	// PropagationStopped reports whether a listener stopped delivery.
	PropagationStopped() bool
	// PreventDefault suppresses the default action without stopping propagation.
	PreventDefault()
	// DefaultPrevented reports whether PreventDefault was called.
	DefaultPrevented() bool
}

// EventTarget receives events. Other packages may implement this interface.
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

// Subscription represents one listener registration.
type Subscription interface {
	// Cancel removes the listener on its owning loop. Repeated calls have no effect.
	Cancel()
}

// DefaultActionHandler performs a target's default action after propagation.
type DefaultActionHandler interface {
	// HandleDefaultAction runs on the owning loop unless the default was prevented.
	HandleDefaultAction(e Event)
}

// ListenerOptions configures a registration. By default a listener runs on
// every matching event, outside capture, and may prevent the default.
type ListenerOptions struct {
	// Capture selects capture instead of bubble listeners.
	Capture bool
	// Once removes the listener before its first invocation.
	Once bool
	// Passive hints that the listener will not prevent the default.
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

// Passive hints that the listener will not call PreventDefault.
func Passive() ListenerOption {
	return func(o *ListenerOptions) { o.Passive = true }
}
