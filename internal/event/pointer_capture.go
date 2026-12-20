package event

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
)

// pointerCapture is the capture state of the mouse pointer, following the
// Pointer Events "pointer capture" model: an author request becomes pending
// and takes effect when the pointer's next event is processed.
type pointerCapture struct {
	pending dom.Element
	active  dom.Element
}

// SetPointerCapture makes el the pending capture target of pointerID. The
// pointer must be active, which a mouse is while a button is held.
func (s *Synthesizer) SetPointerCapture(el dom.Element, pointerID int32) error {
	if el == nil || !el.IsConnected() {
		return fmt.Errorf("setPointerCapture: element is disconnected: %w", dom.InvalidStateError)
	}
	if !s.pointerActive(pointerID) {
		return fmt.Errorf("setPointerCapture: pointer %d: %w", pointerID, dom.NotFoundError)
	}

	s.capture.pending = el

	return nil
}

// ReleasePointerCapture drops el's pending capture of pointerID. Releasing a
// pointer el does not hold is a no-op.
func (s *Synthesizer) ReleasePointerCapture(el dom.Element, pointerID int32) error {
	if !s.pointerActive(pointerID) {
		return fmt.Errorf("releasePointerCapture: pointer %d: %w", pointerID, dom.NotFoundError)
	}
	if s.capture.pending == el {
		s.capture.pending = nil
	}

	return nil
}

// HasPointerCapture reports whether el is the pending or active capture
// target of pointerID.
func (s *Synthesizer) HasPointerCapture(el dom.Element, pointerID int32) bool {
	if el == nil || pointerID != mousePointerID {
		return false
	}

	return s.capture.pending == el || s.capture.active == el
}

// CaptureLeaving releases the captures held inside subtree, which is about to
// leave the document. It returns the lostpointercapture event for the host to
// dispatch on the document once the removal finishes, or nil when the active
// capture is unaffected.
func (s *Synthesizer) CaptureLeaving(subtree dom.Node) *event.PointerEvent {
	c := &s.capture
	if c.pending != nil && within(subtree, c.pending) {
		c.pending = nil
	}
	if c.active == nil || !within(subtree, c.active) {
		return nil
	}

	c.active = nil

	return s.newPointerEvent(event.EventLostPointerCapture, s.lastPos, mouse.ButtonNone, 0)
}

// within reports whether el is subtree or one of its descendants.
func within(subtree dom.Node, el dom.Element) bool {
	return dom.Node(el) == subtree || subtree.Contains(el)
}

// pointerActive reports whether pointerID is a pointer that can be captured.
func (s *Synthesizer) pointerActive(pointerID int32) bool {
	return pointerID == mousePointerID && s.buttons != 0
}

// processPendingCapture makes the pending capture target active. The old
// target hears lostpointercapture, then the new one gotpointercapture.
func (s *Synthesizer) processPendingCapture(pos geom.Point, mods key.Mod) {
	c := &s.capture
	if c.active == c.pending {
		return
	}

	if old := c.active; old != nil {
		s.emitCapture(event.EventLostPointerCapture, old, pos, mods)
	}

	next := c.pending
	if next != nil && !next.IsConnected() {
		next, c.pending = nil, nil
	}

	c.active = next
	if next != nil {
		s.emitCapture(event.EventGotPointerCapture, next, pos, mods)
	}
}

// releaseCapture implicitly releases the capture when the pointer ends.
func (s *Synthesizer) releaseCapture(pos geom.Point, mods key.Mod) {
	s.capture.pending = nil
	s.processPendingCapture(pos, mods)
}

// emitCapture reports a capture change on el, or on the document when el has
// left it.
func (s *Synthesizer) emitCapture(
	kind event.EventType,
	el dom.Element,
	pos geom.Point,
	mods key.Mod,
) {
	pe := s.newPointerEvent(kind, pos, mouse.ButtonNone, mods)
	if !el.IsConnected() {
		s.emit(pe, nil)

		return
	}

	pe.Hit.Target = el
	s.emit(pe, el)
}
