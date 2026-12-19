package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

type ownerBox struct{ v any }

// ConfigureStateNotifier registers fn to be called, without any engine lock
// held, whenever window-visible state changes: opacity, backdrop, color
// scheme, visibility, size, window controls or app-menu hosting. A nil fn
// removes the notifier. fn runs on whichever goroutine caused the change and
// must not block.
func ConfigureStateNotifier(e *Window, fn func()) {
	if e == nil {
		return
	}
	if fn == nil {
		e.stateNotify.Store(nil)
		return
	}
	e.stateNotify.Store(&fn)
}

func (e *Window) notifyState() {
	if fn := e.stateNotify.Load(); fn != nil {
		(*fn)()
	}
}

// NotifyStateChange reports a state change to the registered notifier and
// requests a frame so mounted components re-render.
func NotifyStateChange(e *Window) {
	if e == nil || e.IsClosed() {
		return
	}
	e.notifyState()
	e.RequestFrame()
}

// SetOwner stores v on e so the layer above the engine can find the handle it
// wrapped around e. It keeps that layer's types out of this package.
func SetOwner(e *Window, v any) {
	if e == nil {
		return
	}
	e.owner.Store(&ownerBox{v: v})
}

// Owner returns the value stored with [SetOwner], or nil.
func Owner(e *Window) any {
	if e == nil {
		return nil
	}
	if b := e.owner.Load(); b != nil {
		return b.v
	}
	return nil
}

// ClaimOwner stores v on e only when no owner is set yet and returns the
// owner now stored, so concurrent callers agree on one value.
func ClaimOwner(e *Window, v any) any {
	if e == nil {
		return nil
	}
	box := &ownerBox{v: v}
	if e.owner.CompareAndSwap(nil, box) {
		return v
	}
	return e.owner.Load().v
}

// DeliverToHost dispatches ev to the handle on its loop.
func DeliverToHost(e *Window, ev event.Event) {
	if e == nil || e.IsClosed() {
		return
	}
	e.emit(ev)
}

func (e *Window) emit(ev event.Event) {
	e.loop.DispatchHost(e.dispatch, ev)
}

func (e *Window) EventTarget() event.EventTarget { return e.dispatch.Host }

func (e *Window) DispatchEvent(ev event.Event) bool {
	e.loop.AssertInTask()
	e.dispatch.DispatchLocal(ev, e.dispatch.Host)

	return !ev.DefaultPrevented()
}

// Target returns the handle on the window loop.
func Target(e *Window) dom.Host { return e.dispatch.Host }

// BindHost assigns the public event target before the first loop turn.
func BindHost(e *Window, target dom.Host) {
	internaldom.BindHost(e.doc, target, &e.services)
	e.dispatch.Host = target
}
