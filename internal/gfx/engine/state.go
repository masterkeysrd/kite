package engine

import "github.com/masterkeysrd/kite/core/event"

type ownerBox struct{ v any }

// ConfigureStateNotifier registers fn to be called, without any engine lock
// held, whenever window-visible state changes: opacity, backdrop, color
// scheme, visibility, size, window controls or app-menu hosting. A nil fn
// removes the notifier. fn runs on whichever goroutine caused the change and
// must not block.
func ConfigureStateNotifier(e *Engine, fn func()) {
	if e == nil {
		return
	}
	if fn == nil {
		e.stateNotify.Store(nil)
		return
	}
	e.stateNotify.Store(&fn)
}

func (e *Engine) notifyState() {
	if fn := e.stateNotify.Load(); fn != nil {
		(*fn)()
	}
}

// NotifyStateChange reports a state change to the registered notifier and
// requests a frame so mounted components re-render.
func NotifyStateChange(e *Engine) {
	if e == nil || e.IsClosed() {
		return
	}
	e.notifyState()
	e.RequestFrame()
}

// SetOwner stores v on e so the layer above the engine can find the handle it
// wrapped around e. It keeps that layer's types out of this package.
func SetOwner(e *Engine, v any) {
	if e == nil {
		return
	}
	e.owner.Store(&ownerBox{v: v})
}

// Owner returns the value stored with [SetOwner], or nil.
func Owner(e *Engine) any {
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
func ClaimOwner(e *Engine, v any) any {
	if e == nil {
		return nil
	}
	box := &ownerBox{v: v}
	if e.owner.CompareAndSwap(nil, box) {
		return v
	}
	return e.owner.Load().v
}

// DeliverToDocument dispatches ev on e's document through the normal
// capture, target and bubble phases.
func DeliverToDocument(e *Engine, ev event.Event) {
	if e == nil || e.IsClosed() {
		return
	}
	e.deliver(e.doc, ev)
}
