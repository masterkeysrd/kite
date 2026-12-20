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
	// CaretLayout returns internal text-caret geometry on the document loop,
	// or nil when unavailable.
	CaretLayout() CaretLayout
	// IsUserSelectable reports whether n's text is included in Selection.String.
	IsUserSelectable(dom.Node) bool
	Focus
	PointerCapture
}

// CaretLayout extends document geometry with internal text-caret queries on
// the document loop.
type CaretLayout interface {
	dom.Layout

	// GetScrolledAbsoluteBounds returns the scrolled border box and ancestor
	// clip in logical units on the document loop, or false without layout.
	GetScrolledAbsoluteBounds(dom.Node) (geom.Rect, geom.Rect, bool)
	// GetCaretPosition returns the content-relative coordinates (relative to
	// the content box origin) for the given rune offset in the node.
	GetCaretPosition(n dom.Node, offset int) (geom.Point, bool)
	// MoveCursorVertically returns the new rune offset after moving up (delta < 0)
	// or down (delta > 0) from the content-relative position.
	MoveCursorVertically(n dom.Node, offset, delta int, pos geom.Point) int
	// ByteOffsetAtPoint returns the byte offset within the node at the given
	// content-relative coordinates.
	ByteOffsetAtPoint(n dom.Node, x, y float32) int
	// LayoutVersion identifies the last committed frame.
	LayoutVersion() uint64
}

// CaretLayoutFor returns doc's internal text-caret geometry on the document
// loop, or nil when doc has no host or layout.
func CaretLayoutFor(doc dom.Document) CaretLayout {
	d, ok := doc.(*Document)
	if !ok || d == nil {
		return nil
	}
	d.assertInTask()
	if d.runtime == nil {
		return nil
	}

	return d.runtime.CaretLayout()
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

// PointerCapture holds the pointer capture state of the owning loop. The
// host's synthesizer implements it behind the Element methods of the same
// names.
type PointerCapture interface {
	// SetPointerCapture asks to route pointerID to el before its next event.
	SetPointerCapture(el dom.Element, pointerID int32) error
	// ReleasePointerCapture drops el's pending capture of pointerID.
	ReleasePointerCapture(el dom.Element, pointerID int32) error
	// HasPointerCapture reports whether el holds or awaits pointerID.
	HasPointerCapture(el dom.Element, pointerID int32) bool
	// PointerCaptureLeaving releases captures held inside a connected
	// subtree about to be removed, before unlinking.
	PointerCaptureLeaving(subtree dom.Node)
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
