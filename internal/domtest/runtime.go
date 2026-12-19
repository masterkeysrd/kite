package domtest

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// StandaloneHost provides a runtime binding with optional test dependencies.
type StandaloneHost struct {
	internaldom.Target
	doc         dom.Document
	owner       internaldom.Loop
	scratch     internaldom.DispatchScratch
	Scope       internaldom.CallbackScope
	Geometry    dom.Layout
	Changes     internaldom.Changes
	Focus       internaldom.FocusHandle
	Public      dom.Host
	Unavailable bool
}

var _ dom.Host = (*StandaloneHost)(nil)
var _ internaldom.Runtime = (*StandaloneHost)(nil)

// NewStandaloneHost prepares a binding without installing it on doc.
func NewStandaloneHost(
	doc dom.Document,
	owner internaldom.Loop,
	scope internaldom.CallbackScope,
) *StandaloneHost {
	return &StandaloneHost{doc: doc, owner: owner, Scope: scope}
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
func (h *StandaloneHost) FocusHandle() internaldom.FocusHandle { return h.Focus }

func (h *StandaloneHost) RequestAnimationFrame(func(time.Time)) func() {
	return func() {}
}

func (h *StandaloneHost) AssertInTask() {
	if h.Scope != nil {
		h.Scope.AssertInTask()
	}
}

func (h *StandaloneHost) DispatchState() internaldom.DispatchState {
	return internaldom.DispatchState{DispatchScratch: &h.scratch, Scope: h.Scope}
}

func (h *StandaloneHost) DispatchEvent(ev event.Event) bool {
	internaldom.DispatchLocal(h.DispatchState(), ev, h)

	return !ev.DefaultPrevented()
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
