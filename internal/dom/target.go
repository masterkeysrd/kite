package dom

import (
	"slices"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
)

// Target stores listeners on the owning loop. Its zero value is ready for use.
type Target struct {
	listeners map[dom.EventType][]*registration
	verify    func()
}

var _ dom.EventTarget = (*Target)(nil)

type backedTarget interface {
	listenerStorage() *Target
}

type ListenerStorage interface {
	dom.EventTarget
	backedTarget
}

var _ ListenerStorage = (*Target)(nil)

type registration struct {
	options   dom.ListenerOptions
	target    *Target
	typ       dom.EventType
	listener  dom.Listener
	cancelled atomic.Bool
}

var _ dom.Subscription = (*registration)(nil)

// BindOwner connects registration changes to the target's own mutation check.
func BindOwner(t ListenerStorage, verify func()) { t.listenerStorage().verify = verify }

func (t *Target) listenerStorage() *Target { return t }

// EventTarget returns the standalone target when not overridden by a host.
func (t *Target) EventTarget() dom.EventTarget { return t }

// DispatchEvent dispatches at a standalone target without a loop.
func (t *Target) DispatchEvent(ev dom.Event) bool {
	d := acquireDetached()
	defer releaseDetached(d)
	d.Dispatch(ev, []dom.EventTarget{t})

	return !ev.DefaultPrevented()
}

// AddEventListener registers fn on the owning loop until cancelled.
func (t *Target) AddEventListener(
	typ dom.EventType,
	fn dom.Listener,
	opts ...dom.ListenerOption,
) dom.Subscription {
	if t.verify != nil {
		t.verify()
	}

	reg := &registration{target: t, typ: typ, listener: fn}
	for _, option := range opts {
		option(&reg.options)
	}
	if t.listeners == nil {
		t.listeners = make(map[dom.EventType][]*registration)
	}
	t.listeners[typ] = append(t.listeners[typ], reg)

	return reg
}

// Cancel removes the registration on the owner loop, including during dispatch.
func (r *registration) Cancel() {
	if r.cancelled.Load() {
		return
	}

	t := r.target
	if t.verify != nil {
		t.verify()
	}
	if r.cancelled.CompareAndSwap(false, true) {
		regs := t.listeners[r.typ]
		i := slices.Index(regs, r)
		t.listeners[r.typ] = slices.Delete(regs, i, i+1)
	}
}

func storageOf(target dom.EventTarget) *Target {
	if backed, ok := target.(backedTarget); ok {
		return backed.listenerStorage()
	}
	if node, ok := target.(dom.Node); ok {
		if base := asBase(node); base != nil {
			return &base.Target
		}
	}

	return nil
}
