package domtest

import (
	"context"
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/focus"
)

// StandaloneHost provides a runtime binding with optional test dependencies.
// Its focus manager treats every element as rendered; replace Manager before
// BindFocus to supply a rendered check. Focus works only after BindFocus.
type StandaloneHost struct {
	internaldom.Target
	internaldom.Realm
	*focus.Manager
	now          time.Time
	timeouts     internaldom.Timeouts
	doc          dom.Document
	owner        internaldom.Loop
	scratch      internaldom.DispatchScratch
	Scope        internaldom.CallbackScope
	Geometry     dom.Layout
	TextGeometry internaldom.CaretLayout
	Selectable   func(dom.Node) bool
	Changes      internaldom.Changes
	Capture      internaldom.PointerCapture
	Public       dom.Host
	Unavailable  bool
}

var _ dom.Host = (*StandaloneHost)(nil)
var _ internaldom.Runtime = (*StandaloneHost)(nil)

// NewStandaloneHost prepares a binding without installing it on doc.
func NewStandaloneHost(
	doc dom.Document,
	owner internaldom.Loop,
	scope internaldom.CallbackScope,
) *StandaloneHost {
	h := &StandaloneHost{
		Manager: focus.NewManager(doc, nil),
		doc:     doc,
		owner:   owner,
		Scope:   scope,
	}
	h.Realm = internaldom.NewRealm(h.AssertInTask, h.DispatchState, h.schedule)

	return h
}

func (h *StandaloneHost) schedule(d time.Duration, fn func()) {
	h.timeouts.Add(h.now.Add(max(0, d)), fn)
}

// Advance moves the fixture's clock and delivers due tasks on its owner.
// Without a scheduler the test goroutine serves as the host loop.
func (h *StandaloneHost) Advance(d time.Duration) {
	h.AssertInTask()
	h.now = h.now.Add(d)
	if h.owner == nil {
		h.timeouts.Drain(h.now, func(fn func()) { fn() })
	} else if !h.owner.IsClosed() {
		h.timeouts.Drain(h.now, h.owner.Scheduler().QueueMacrotask)
	}
}

func (h *StandaloneHost) Host() dom.Host {
	if h.Unavailable {
		return nil
	}
	if h.Public != nil {
		return h.Public
	}

	return h
}

func (h *StandaloneHost) Loop() internaldom.Loop {
	if h.Unavailable {
		return nil
	}

	return h.owner
}

func (h *StandaloneHost) Document() dom.Document               { return h.doc }
func (h *StandaloneHost) Layout() dom.Layout                   { return h.Geometry }
func (h *StandaloneHost) CaretLayout() internaldom.CaretLayout { return h.TextGeometry }

func (h *StandaloneHost) IsUserSelectable(n dom.Node) bool {
	return h.Selectable == nil || h.Selectable(n)
}

// SetPointerCapture reports no active pointer unless Capture is installed.
func (h *StandaloneHost) SetPointerCapture(el dom.Element, pointerID int32) error {
	if h.Capture == nil {
		return fmt.Errorf("pointer %d is not active: %w", pointerID, dom.NotFoundError)
	}

	return h.Capture.SetPointerCapture(el, pointerID)
}

// ReleasePointerCapture reports no active pointer unless Capture is installed.
func (h *StandaloneHost) ReleasePointerCapture(el dom.Element, pointerID int32) error {
	if h.Capture == nil {
		return fmt.Errorf("pointer %d is not active: %w", pointerID, dom.NotFoundError)
	}

	return h.Capture.ReleasePointerCapture(el, pointerID)
}

// HasPointerCapture is false unless Capture is installed.
func (h *StandaloneHost) HasPointerCapture(el dom.Element, pointerID int32) bool {
	return h.Capture != nil && h.Capture.HasPointerCapture(el, pointerID)
}

// PointerCaptureLeaving forwards to Capture when installed.
func (h *StandaloneHost) PointerCaptureLeaving(subtree dom.Node) {
	if h.Capture != nil {
		h.Capture.PointerCaptureLeaving(subtree)
	}
}

// BindFocus installs the host on its document through the focus manager.
func (h *StandaloneHost) BindFocus() *focus.Manager {
	h.Manager.BindHost(h)

	return h.Manager
}

func (h *StandaloneHost) RequestAnimationFrame(func(time.Time)) func() {
	return func() {}
}

func (h *StandaloneHost) AssertInTask() {
	if h.Scope != nil {
		h.Scope.AssertInTask()
	}
}

func (h *StandaloneHost) DispatchState() internaldom.DispatchState {
	state := internaldom.DispatchState{DispatchScratch: &h.scratch, Scope: h.Scope}
	if h.owner != nil {
		state.Context = scheduler.WithTask(context.Background(), h.owner.Scheduler())
	}

	return state
}

func (h *StandaloneHost) DispatchEvent(ev event.Event) bool {
	return internaldom.DispatchLocal(h.DispatchState(), ev, h)
}

func (h *StandaloneHost) Scrolled(node dom.Node, from, to geom.Point) {
	if h.Changes != nil {
		h.Changes.Scrolled(node, from, to)
	}
}

func (h *StandaloneHost) SelectionChanged(doc dom.Document) {
	if h.Changes != nil {
		h.Changes.SelectionChanged(doc)
	}
}
