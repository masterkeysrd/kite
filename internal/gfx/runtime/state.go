package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/focus"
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
	e.loop.DispatchHost(e.eventHost, ev)
}

func (e *Window) DispatchEvent(ev event.Event) bool {
	e.loop.AssertInTask()
	return internaldom.DispatchLocal(e.loop.DispatchState(), ev, e.eventHost)
}

// Target returns the handle on the window loop.
func Target(e *Window) dom.Host { return e.eventHost }

type documentRuntime struct {
	internaldom.Changes
	*focus.Manager
	window *Window
	target dom.Host
}

var _ internaldom.Runtime = documentRuntime{}

func (r documentRuntime) Host() dom.Host         { return r.target }
func (r documentRuntime) Loop() internaldom.Loop { return r.window }
func (r documentRuntime) AssertInTask()          { r.window.loop.AssertInTask() }

func (r documentRuntime) DispatchState() internaldom.DispatchState {
	return r.window.loop.DispatchState()
}

func (r documentRuntime) CaretLayout() internaldom.CaretLayout {
	if r.window.layout == nil {
		return nil
	}

	return r.window.layout
}

func (r documentRuntime) Geometry() internaldom.Geometry {
	if r.window.layout == nil {
		return nil
	}

	return r.window.layout
}

func (r documentRuntime) IsUserSelectable(n dom.Node) bool {
	if r.window.layout == nil {
		return true
	}

	return r.window.layout.IsUserSelectable(n)
}

func (r documentRuntime) SetPointerCapture(el dom.Element, pointerID int32) error {
	if r.window.synth == nil {
		return dom.NotFoundError
	}

	return r.window.synth.SetPointerCapture(el, pointerID)
}

func (r documentRuntime) ReleasePointerCapture(el dom.Element, pointerID int32) error {
	if r.window.synth == nil {
		return dom.NotFoundError
	}

	return r.window.synth.ReleasePointerCapture(el, pointerID)
}

func (r documentRuntime) HasPointerCapture(el dom.Element, pointerID int32) bool {
	return r.window.synth != nil && r.window.synth.HasPointerCapture(el, pointerID)
}

// PointerCaptureLeaving releases a capture held by a removed subtree and
// reports lostpointercapture on the document after the removal finishes.
func (r documentRuntime) PointerCaptureLeaving(subtree dom.Node) {
	e := r.window
	if e.synth == nil {
		return
	}

	lost := e.synth.CaptureLeaving(subtree)
	if lost == nil {
		return
	}

	e.sched.QueueMicrotask(func() { e.deliver(e.doc, lost) })
}

func (r documentRuntime) ShowPopover(el dom.Element, opts dom.PopoverOptions) error {
	return r.window.popovers.ShowPopover(el, opts)
}

func (r documentRuntime) HidePopover(el dom.Element) error {
	return r.window.popovers.HidePopover(el)
}

func (r documentRuntime) TogglePopover(
	el dom.Element,
	opts dom.TogglePopoverOptions,
) (bool, error) {
	return r.window.popovers.TogglePopover(el, opts)
}

func (r documentRuntime) IsPopoverOpen(el dom.Element) bool {
	return r.window.popovers.IsPopoverOpen(el)
}

func (r documentRuntime) PopoverSource(el dom.Element) dom.Element {
	return r.window.popovers.PopoverSource(el)
}

func (r documentRuntime) PopoverLeaving(subtree dom.Node) {
	r.window.popovers.PopoverLeaving(subtree)
}

// BindHost assigns the public event target before the first loop turn.
func BindHost(e *Window, target dom.Host) {
	r := documentRuntime{
		Changes: &e.loop,
		Manager: e.focus,
		window:  e,
		target:  target,
	}
	e.focus.BindHost(r)
	e.eventHost = target
}

// BindSteppedHost connects a stepped test window to its application before use.
func BindSteppedHost(e *Window, target dom.Host, app event.EventTarget) {
	BindHost(e, target)
	SetWindowFocused(e, true)
	e.steppedApp = app
}

// SteppedApplication returns the application target for a stepped window only.
func SteppedApplication(e *Window) event.EventTarget { return e.steppedApp }
