package event

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/internal/event/interest"
)

type closeInterest = interest.State

// registration holds a single listener registration on an EventTarget.
type registration struct {
	id        uint64
	fn        Listener
	capture   bool
	once      bool
	passive   bool
	cancelled atomic.Bool
}

func (r *registration) SetCapture(v bool) { r.capture = v }
func (r *registration) SetOnce(v bool)    { r.once = v }
func (r *registration) SetPassive(v bool) { r.passive = v }

// subscription wraps a *registration and the target it belongs to.
type subscription struct {
	reg    *registration
	target EventTarget
}

// Cancel removes the listener. Idempotent.
func (s *subscription) Cancel() {
	if s.reg.cancelled.CompareAndSwap(false, true) {
		s.target.RemoveRegistration(s.reg.id)
	}
}

// regIDGen is the global registration ID counter.
var regIDGen atomic.Uint64

func nextRegID() uint64 { return regIDGen.Add(1) }

// Target manages event listeners for a single object. It should
// be embedded in (or stored alongside) objects that need to receive
// events.
//
// Target is not safe for concurrent use; it must be accessed from the
// single main-loop goroutine.
type Target struct {
	listeners map[EventType][]*registration
	closeInterest
}

func (t *Target) publishInterest(typ EventType) {
	if typ == EventCloseRequest {
		interest.Publish(&t.closeInterest, len(t.listeners[typ]))
	}
}

func NewTarget() *Target { return &Target{} }

var _ EventTarget = (*Target)(nil)

// EventTarget implements EventTarget.
func (t *Target) EventTarget() EventTarget {
	return nil
}

// AddEventListener registers fn as a listener for event of type typ on this
// target. Options control the phase (capture vs bubble), auto-cancellation
// (once), and the passive hint. The returned Subscription can be used to
// remove the listener without pointer comparison.
func (t *Target) AddEventListener(typ EventType, fn Listener, opts ...Option) Subscription {
	reg := &registration{
		id: nextRegID(),
		fn: fn,
	}
	for _, o := range opts {
		o(reg)
	}
	if t.listeners == nil {
		t.listeners = make(map[EventType][]*registration)
	}
	t.listeners[typ] = append(t.listeners[typ], reg)
	t.publishInterest(typ)
	return &subscription{reg: reg, target: t}
}

// RemoveRegistration removes the registration with the given id.
func (t *Target) RemoveRegistration(id uint64) {
	for typ, regs := range t.listeners {
		for i, r := range regs {
			if r.id == id {
				// Avoid memory leak by setting the last element to nil before slicing
				copy(regs[i:], regs[i+1:])
				regs[len(regs)-1] = nil
				t.listeners[typ] = regs[:len(regs)-1]
				t.publishInterest(typ)
				return
			}
		}
	}
}

// DispatchTo fires listeners on this target for the given event. It
// respects the phase and the once flag. Cancelled registrations are
// purged after each call.
func (t *Target) DispatchTo(e Event) {
	if isInteractionEvent(e.Type()) && isDisabled(e.CurrentTarget()) {
		return
	}
	typ := e.Type()
	regs := t.listeners[typ]
	if len(regs) == 0 {
		return
	}

	// Snapshot to avoid aliasing during mutation.
	snap := make([]*registration, len(regs))
	copy(snap, regs)

	phase := e.Phase()
	for _, reg := range snap {
		if reg.cancelled.Load() {
			continue
		}
		// Only fire on the correct phase.
		if phase == PhaseCapture && !reg.capture {
			continue
		}
		if phase == PhaseBubble && reg.capture {
			continue
		}
		t.invoke(reg, e)
		if e.PropagationStopped() {
			break
		}
	}

	// Purge cancelled registrations.
	surviving := t.listeners[typ][:0]
	for _, reg := range t.listeners[typ] {
		if !reg.cancelled.Load() {
			surviving = append(surviving, reg)
		}
	}
	// Avoid memory leak by setting unused elements in the slice's tail to nil
	for i := len(surviving); i < len(t.listeners[typ]); i++ {
		t.listeners[typ][i] = nil
	}
	t.listeners[typ] = surviving
	if len(surviving) == 0 {
		t.publishInterest(typ)
	}
}

// DispatchToTarget invokes capture-registered listeners followed by
// bubble-registered listeners for the target phase. This mirrors the
// DOM specification where the target phase fires capture listeners then
// bubble listeners in registration order.
func (t *Target) DispatchToTarget(e Event) {
	if isInteractionEvent(e.Type()) && isDisabled(e.CurrentTarget()) {
		return
	}
	typ := e.Type()
	regs := t.listeners[typ]
	if len(regs) == 0 {
		return
	}

	// Work on a copy so we don't alias the backing array.
	snap := make([]*registration, len(regs))
	copy(snap, regs)

	// Capture-phase registrations first.
	for _, reg := range snap {
		if !reg.capture || reg.cancelled.Load() {
			continue
		}
		t.invoke(reg, e)
		if e.PropagationStopped() {
			break
		}
	}

	if !e.PropagationStopped() {
		// Bubble-phase registrations.
		for _, reg := range snap {
			if reg.capture || reg.cancelled.Load() {
				continue
			}
			t.invoke(reg, e)
			if e.PropagationStopped() {
				break
			}
		}
	}

	// Purge cancelled registrations.
	surviving := t.listeners[typ][:0]
	for _, reg := range t.listeners[typ] {
		if !reg.cancelled.Load() {
			surviving = append(surviving, reg)
		}
	}
	// Avoid memory leak by setting unused elements in the slice's tail to nil
	for i := len(surviving); i < len(t.listeners[typ]); i++ {
		t.listeners[typ][i] = nil
	}
	t.listeners[typ] = surviving
	if len(surviving) == 0 {
		t.publishInterest(typ)
	}
}

func (t *Target) invoke(reg *registration, e Event) {
	if reg.once {
		reg.cancelled.Store(true)
	}
	reg.fn(e)
}

type disableable interface {
	IsDisabled() bool
}

func isDisabled(et EventTarget) bool {
	if et == nil {
		return false
	}
	if userTarget := et.EventTarget(); userTarget != nil {
		if d, ok := userTarget.(disableable); ok && d.IsDisabled() {
			return true
		}
	}
	if d, ok := et.(disableable); ok && d.IsDisabled() {
		return true
	}
	return false
}

func isInteractionEvent(typ EventType) bool {
	switch typ {
	case EventClick,
		EventMouseDown,
		EventMouseUp,
		EventMouseMove,
		EventDrag,
		EventWheel,
		EventKeyDown,
		EventKeyUp,
		EventDblClick,
		EventAuxClick,
		EventContextMenu:
		return true
	default:
		return false
	}
}
