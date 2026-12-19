package dom

import (
	"context"

	"github.com/masterkeysrd/kite/core/dom"
)

// EventInit describes properties fixed by the event constructor.
type EventInit struct {
	Bubbles     bool
	Interaction bool
}

// BaseEvent holds the state shared by events throughout dispatch.
type BaseEvent struct {
	typ              dom.EventType
	ctx              context.Context
	target           dom.EventTarget
	original         dom.EventTarget
	currentTarget    dom.EventTarget
	pending          func()
	phase            dom.EventPhase
	propagationStop  bool
	defaultPrevented bool
	init             EventInit
}

var _ dom.Event = (*BaseEvent)(nil)

type dispatchable interface {
	dom.Event
	eventBase() *BaseEvent
}

var _ dispatchable = (*BaseEvent)(nil)

// NewEvent initializes the state embedded by concrete events.
func NewEvent(typ dom.EventType, init EventInit) BaseEvent {
	return BaseEvent{typ: typ, init: init}
}

// OfferDefault keeps the first action offered during dispatch.
func OfferDefault(e *BaseEvent, action func()) {
	if e.pending == nil {
		e.pending = action
	}
}

func (b *BaseEvent) eventBase() *BaseEvent { return b }

// Type returns the event name.
func (b *BaseEvent) Type() dom.EventType { return b.typ }

// Context returns the dispatch task context, or a background context without a loop.
func (b *BaseEvent) Context() context.Context {
	if b.ctx == nil {
		return context.Background()
	}

	return b.ctx
}

// Target returns the target visible at this step.
func (b *BaseEvent) Target() dom.EventTarget { return b.target }

// OriginalTarget returns the innermost dispatch target.
func (b *BaseEvent) OriginalTarget() dom.EventTarget { return b.original }

// CurrentTarget returns the target whose listener is running.
func (b *BaseEvent) CurrentTarget() dom.EventTarget { return b.currentTarget }

// Phase returns the current dispatch phase.
func (b *BaseEvent) Phase() dom.EventPhase { return b.phase }

// Bubbles reports whether ancestors receive the event after the target.
func (b *BaseEvent) Bubbles() bool { return b.init.Bubbles }

// StopPropagation stops delivery to subsequent listeners.
func (b *BaseEvent) StopPropagation() { b.propagationStop = true }

// PropagationStopped reports whether delivery was stopped.
func (b *BaseEvent) PropagationStopped() bool { return b.propagationStop }

// PreventDefault suppresses the event's default action.
func (b *BaseEvent) PreventDefault() { b.defaultPrevented = true }

// DefaultPrevented reports whether the default was prevented.
func (b *BaseEvent) DefaultPrevented() bool { return b.defaultPrevented }
