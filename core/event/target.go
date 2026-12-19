package event

import (
	"slices"
	"sync/atomic"

	"github.com/masterkeysrd/kite/internal/event/interest"
)

type closeInterest = interest.State
type registration = interest.Registration[Listener]
type settings registration

var _ OptionSetter = (*settings)(nil)

func (r *settings) SetCapture(v bool) { r.Capture = v }
func (r *settings) SetOnce(v bool)    { r.Once = v }
func (r *settings) SetPassive(v bool) { r.Passive = v }

type subscription struct {
	reg    *registration
	target *Target
}

var _ Subscription = (*subscription)(nil)

// Cancel removes the listener. Idempotent.
func (s *subscription) Cancel() {
	if s.reg.Cancelled.CompareAndSwap(false, true) {
		s.target.RemoveRegistration(s.reg.ID)
	}
}

var regIDGen atomic.Uint64

// Target stores listener registrations for an object on its owning loop.
// Embed it in objects that receive events. Its zero value is ready for use.
type Target struct {
	listeners map[EventType][]*registration
	closeInterest
}

var _ EventTarget = (*Target)(nil)

// NewTarget creates an empty event target.
func NewTarget() *Target { return &Target{} }

// EventTarget implements EventTarget.
func (t *Target) EventTarget() EventTarget { return nil }

// AddEventListener registers fn on the owning loop with the given options.
// The returned subscription removes the registration without comparing functions.
func (t *Target) AddEventListener(typ EventType, fn Listener, opts ...Option) Subscription {
	reg := &registration{ID: regIDGen.Add(1), Listener: fn}
	for _, option := range opts {
		option((*settings)(reg))
	}
	if t.listeners == nil {
		t.listeners = make(map[EventType][]*registration)
	}
	t.listeners[typ] = append(t.listeners[typ], reg)
	t.publishInterest(typ)

	return &subscription{reg: reg, target: t}
}

// ListenerSnapshot borrows the registrations for typ on the owning loop.
// The view is valid until the next change to those registrations.
func (t *Target) ListenerSnapshot(typ EventType) interest.Snapshot[Listener] {
	return interest.View(t.listeners[typ])
}

// RemoveRegistration removes the registration with the given id on the owning loop.
func (t *Target) RemoveRegistration(id uint64) {
	for typ, regs := range t.listeners {
		for i, reg := range regs {
			if reg.ID != id {
				continue
			}
			reg.Cancelled.Store(true)
			t.listeners[typ] = slices.Delete(regs, i, i+1)
			t.publishInterest(typ)

			return
		}
	}
}

func (t *Target) publishInterest(typ EventType) {
	if typ == EventCloseRequest {
		interest.Publish(&t.closeInterest, len(t.listeners[typ]))
	}
}
