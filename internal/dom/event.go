package dom

import (
	"context"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
)

// EventInit describes properties fixed by the event constructor.
type EventInit struct {
	// Bubbles delivers the event to ancestors after target delivery.
	Bubbles bool
	// Cancelable permits default prevention by non-passive listeners.
	Cancelable bool
	// Composed allows delivery outside a private control subtree.
	Composed bool
	// Interaction suppresses delivery on disabled controls.
	Interaction bool
	// DocumentBubbles overrides Bubbles for document-only bubbling.
	DocumentBubbles bool
}

// BaseEvent holds the state shared by events throughout dispatch.
type BaseEvent struct {
	typ              dom.EventType
	ctx              context.Context
	target           dom.EventTarget
	currentTarget    dom.EventTarget
	pending          func()
	path             []dispatchEntry
	host             dom.Host
	stamp            time.Duration
	phase            dom.EventPhase
	propagationStop  bool
	immediate        bool
	dispatching      bool
	trusted          bool
	defaultPrevented bool
	passive          bool
	init             EventInit
}

var _ dom.Event = (*BaseEvent)(nil)

type dispatchable interface {
	dom.Event
	eventBase() *BaseEvent
}

var _ dispatchable = (*BaseEvent)(nil)

var eventOrigin = time.Now()

// NewEvent initializes the state embedded by concrete events.
func NewEvent(typ dom.EventType, init EventInit) BaseEvent {
	return BaseEvent{typ: typ, init: init, stamp: time.Since(eventOrigin)}
}

func (b *BaseEvent) finish() {
	if len(b.path) != 0 {
		b.target = b.path[len(b.path)-1].visible
	}
	b.path, b.host, b.currentTarget = nil, nil, nil
	b.phase = dom.PhaseNone
	b.passive, b.dispatching = false, false
	b.propagationStop, b.immediate = false, false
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

// Target returns the destination visible to the current listener.
func (b *BaseEvent) Target() dom.EventTarget { return b.target }

// CurrentTarget returns the receiver during dispatch and nil afterward.
func (b *BaseEvent) CurrentTarget() dom.EventTarget { return b.currentTarget }

// Phase returns the current dispatch phase or PhaseNone outside dispatch.
func (b *BaseEvent) Phase() dom.EventPhase { return b.phase }

// Cancelable reports whether listeners can prevent the default action.
func (b *BaseEvent) Cancelable() bool { return b.init.Cancelable }

// Composed reports whether delivery crosses private control boundaries.
func (b *BaseEvent) Composed() bool { return b.init.Composed }

// IsTrusted reports whether the runtime initiated delivery.
func (b *BaseEvent) IsTrusted() bool { return b.trusted }

// TimeStamp returns the creation time relative to Kite's event clock.
func (b *BaseEvent) TimeStamp() time.Duration { return b.stamp }

// StopPropagation stops delivery after the current target.
func (b *BaseEvent) StopPropagation() { b.propagationStop = true }

// StopImmediatePropagation skips all remaining listeners and targets.
func (b *BaseEvent) StopImmediatePropagation() { b.propagationStop, b.immediate = true, true }

// PropagationStopped reports either stop request during dispatch.
func (b *BaseEvent) PropagationStopped() bool { return b.propagationStop }

// DefaultPrevented reports whether a listener canceled the default action.
func (b *BaseEvent) DefaultPrevented() bool { return b.defaultPrevented }

// Bubbles reports whether ancestors receive the bubble phase.
func (b *BaseEvent) Bubbles() bool {
	if b.init.DocumentBubbles {
		_, document := b.target.(dom.Document)

		return document
	}

	return b.init.Bubbles
}

// ComposedPath returns a copy of the visible path, or nil outside dispatch.
func (b *BaseEvent) ComposedPath() []dom.EventTarget {
	if b.currentTarget == nil {
		return nil
	}
	if len(b.path) == 0 {
		return []dom.EventTarget{b.target}
	}

	var path []dom.EventTarget
	for _, entry := range b.path {
		if len(path) == 0 && entry.current != b.target {
			continue
		}
		path = append(path, entry.current)
	}
	if b.host != nil {
		path = append(path, b.host)
	}

	return path
}

// PreventDefault suppresses the event's default action.
func (b *BaseEvent) PreventDefault() {
	if b.init.Cancelable && !b.passive {
		b.defaultPrevented = true
	}
}
