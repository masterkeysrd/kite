package dom

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
)

// Target stores listeners on the owning loop. Its zero value is ready for use.
type Target struct {
	listeners         map[dom.EventType]listenerGroup
	verify            func()
	defaultAction     func(dom.Event)
	activation        func(dom.Event)
	finishComposition func(string)
}

func SetDefaultAction(target ListenerStorage, fn func(dom.Event)) {
	t := target.listenerStorage()
	if t.verify != nil {
		t.verify()
	}
	t.defaultAction = fn
}

// SetCompositionFinisher registers the internal hook that commits or discards
// an active input method session before compositionend is dispatched.
func SetCompositionFinisher(target ListenerStorage, fn func(string)) {
	t := target.listenerStorage()
	if t.verify != nil {
		t.verify()
	}
	t.finishComposition = fn
}

// FinishComposition invokes target's registered composition finisher, if any.
func FinishComposition(target dom.EventTarget, commit string) {
	if t := storageOf(target); t != nil && t.finishComposition != nil {
		t.finishComposition(commit)
	}
}

type listenerGroup []*registration

type registration struct {
	target  *Target
	typ     dom.EventType
	fn      dom.Listener
	options dom.ListenerOptions
	detach  func()
}

var _ dom.Subscription = (*registration)(nil)
var _ dom.EventTarget = (*Target)(nil)

type backedTarget interface {
	listenerStorage() *Target
}

// ListenerStorage gives hosts private access to registrations without
// promoting more than dom.EventTarget publicly.
type ListenerStorage interface {
	dom.EventTarget
	backedTarget
}

var _ ListenerStorage = (*Target)(nil)

// BindOwner connects registration changes to the target's own mutation check.
func BindOwner(t ListenerStorage, verify func()) { t.listenerStorage().verify = verify }

func (t *Target) listenerStorage() *Target { return t }

// DispatchEvent dispatches at a detached target without a loop.
func (t *Target) DispatchEvent(ev dom.Event) bool {
	return DispatchLocal(DispatchState{}, ev, t)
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
	r := &registration{typ: typ, fn: fn}
	for _, option := range opts {
		option(&r.options)
	}
	if signal := r.options.Signal; signal != nil {
		r.options.Signal = nil
		r.detach = onAbort(signal, r.Cancel)
		if r.detach == nil {
			return r
		}
	}

	if t.listeners == nil {
		t.listeners = make(map[dom.EventType]listenerGroup)
	}
	r.target = t
	t.listeners[typ] = append(t.listeners[typ], r)

	return r
}

// Cancel removes the registration on its owning task and detaches its hook.
func (r *registration) Cancel() {
	t := r.target
	if t == nil {
		return
	}
	if t.verify != nil {
		t.verify()
	}
	r.target = nil
	group := t.listeners[r.typ]
	i := slices.Index(group, r)
	t.listeners[r.typ] = slices.Delete(group, i, i+1)
	if r.detach != nil {
		r.detach()
		r.detach = nil
	}
}

func (g listenerGroup) deliver(e dom.Event, base *BaseEvent, scope CallbackScope, capture bool) {
	for _, r := range g {
		if base.immediate {
			return
		}
		if r.options.Capture != capture || r.target == nil {
			continue
		}
		if r.options.Once {
			r.Cancel()
		}
		r.invoke(e, base, scope)
	}
}

func (r *registration) invoke(e dom.Event, base *BaseEvent, scope CallbackScope) {
	previous := base.passive
	base.passive = r.options.Passive
	defer func() { base.passive = previous }()

	if scope == nil {
		r.fn(e)
	} else {
		scope.AssertInTask()
		scope.InvokeListener(r.fn, e)
	}
}

func storageOf(target dom.EventTarget) *Target {
	if backed, ok := target.(backedTarget); ok {
		return backed.listenerStorage()
	}

	return nil
}
