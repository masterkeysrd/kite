package dom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/scheduler"
)

// Runtime is the document's immutable link to its host. Only Loop may be
// called outside the document task or setup.
type Runtime interface {
	// Host returns the public event target presenting this document.
	Host() dom.Host
	// Loop returns the scheduling and shutdown link from any goroutine.
	Loop() Loop
	Changes
	// AssertInTask checks document access in strict builds.
	AssertInTask()
	// DispatchState supplies the owning loop's event working state.
	DispatchState() DispatchState
	Focus
}

// Focus moves focus on the owning loop. The host's focus manager implements
// it, so hosts embed the manager instead of forwarding each method.
type Focus interface {
	// RequestFocus asks for programmatic focus; nil clears it.
	RequestFocus(el dom.Element)
	// FocusLeaving reports removal of a focused subtree before unlinking.
	FocusLeaving(subtree dom.Node)
	// FocusNext and FocusPrev report whether traversal found a candidate.
	FocusNext() bool
	FocusPrev() bool
	// NavigateFocus reports whether directional navigation moved focus.
	NavigateFocus(dir dom.Direction) bool
	// PushScope saves focus and confines navigation to scope.
	PushScope(scope *dom.FocusScope)
	// PopScope leaves the active scope and attempts to restore focus.
	PopScope()
	// ActiveScope returns the host's current focus scope.
	ActiveScope() *dom.FocusScope
}

// Changes reports document mutations to the host on the owning loop.
type Changes interface {
	Scrolled(dom.Node, geom.Point, geom.Point)
	SelectionChanged(dom.Document)
}

// CallbackScope checks access and runs listeners with loop checkpoints.
type CallbackScope interface {
	// AssertInTask checks that the current task owns the document.
	AssertInTask()
	// InvokeListener runs a listener followed by its microtask checkpoint.
	InvokeListener(dom.Listener, dom.Event)
}

// Loop exposes document scheduling and teardown independently of DOM task scope.
type Loop interface {
	// Scheduler returns the document queue to callers on any goroutine.
	Scheduler() scheduler.Scheduler
	// IsClosed reports from any goroutine whether the loop rejects work.
	IsClosed() bool
	// OnStop registers fn from any goroutine for permanent shutdown.
	// The loop goroutine runs fn once in task scope so cleanup can mutate
	// the DOM. If already stopped, OnStop runs fn immediately on the
	// calling goroutine, without granting DOM access.
	OnStop(fn func())
}

// LoopFor reads the immutable scheduling link without entering the DOM.
func LoopFor(doc dom.Document) Loop {
	if r := runtimeFor(doc); r != nil {
		return r.Loop()
	}

	return nil
}

func runtimeFor(doc dom.Document) Runtime {
	if d, ok := doc.(*Document); ok && d != nil {
		return d.runtime
	}

	return nil
}
