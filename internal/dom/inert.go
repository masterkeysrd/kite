package dom

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
)

// inertAttribute is the boolean attribute reflected by Element.Inert.
const inertAttribute = "inert"

// Inert reports whether the inert attribute is present.
func (e *Element) Inert() bool {
	e.assertInTask()

	return e.HasAttribute(inertAttribute)
}

// SetInert adds or removes the inert attribute. A connected subtree that turns
// inert releases focus held by one of its descendants.
func (e *Element) SetInert(inert bool) {
	e.assertMutable()

	if !inert {
		e.RemoveAttribute(inertAttribute)

		return
	}

	e.SetAttribute(inertAttribute, "")
	if e.connected {
		blurIfInert(e.ownerDocument)
	}
}

// PushModal places el on top of the document's modal stack, making everything
// outside it (and outside overlays stacked above it) inert.
func PushModal(doc dom.Document, el dom.Element) {
	d, ok := doc.(*Document)
	if !ok || el == nil {
		return
	}

	d.assertMutable()
	d.modals = slices.DeleteFunc(d.modals, func(m dom.Element) bool {
		return m == el
	})
	d.modals = append(d.modals, el)
	d.MarkNeedsSync()
	blurIfInert(d)
}

// PopModal removes el from the modal stack.
func PopModal(doc dom.Document, el dom.Element) {
	d, ok := doc.(*Document)
	if !ok || el == nil {
		return
	}

	d.assertMutable()

	before := len(d.modals)
	d.modals = slices.DeleteFunc(d.modals, func(m dom.Element) bool {
		return m == el
	})
	if len(d.modals) != before {
		d.MarkNeedsSync()
	}
}

// TopModal returns the topmost connected modal element, or nil.
func TopModal(doc dom.Document) dom.Element {
	d, ok := doc.(*Document)
	if !ok {
		return nil
	}

	d.assertInTask()

	return d.topModal()
}

// IsInert reports whether n ignores user interaction. That holds when n or an
// inclusive ancestor has the inert attribute, or when a modal element is open
// and n is connected but outside it and outside every overlay stacked above it.
func IsInert(n dom.Node) bool {
	inert, _ := InertState(n)

	return inert
}

// InertState reports whether n is inert and whether its whole subtree is. A
// node outside an open modal is inert, but an ancestor of the modal (or of an
// overlay above it) is not prunable because interactive content lives below
// it. An inert attribute always makes the whole subtree prunable.
func InertState(n dom.Node) (inert, prune bool) {
	if n == nil {
		return false, false
	}

	d, _ := n.OwnerDocument().(*Document)
	var modal dom.Element
	var above []dom.Element
	if d != nil && len(d.modals) != 0 && n.IsConnected() {
		modal = d.topModal()
		above = d.overlaysAbove(modal)
	}

	inModal := false
	for cur := n; cur != nil; cur = nextInertAncestor(cur) {
		el, isElement := cur.(dom.Element)
		if !isElement {
			continue
		}

		if el.Inert() {
			return true, true
		}

		if modal != nil && (cur == dom.Node(modal) || slices.Contains(above, el)) {
			inModal = true
		}
	}

	if modal == nil || inModal {
		return false, false
	}

	return true, !containsAny(n, modal, above)
}

// containsAny reports whether n is an inclusive ancestor of modal or of any
// element in others.
func containsAny(n dom.Node, modal dom.Element, others []dom.Element) bool {
	if isInclusiveAncestor(n, modal) {
		return true
	}

	for _, other := range others {
		if isInclusiveAncestor(n, other) {
			return true
		}
	}

	return false
}

func isInclusiveAncestor(ancestor dom.Node, el dom.Element) bool {
	for cur := dom.Node(el); cur != nil; cur = nextInertAncestor(cur) {
		if cur == ancestor {
			return true
		}
	}

	return false
}

// nextInertAncestor climbs one level, leaving a UA shadow subtree through its
// host.
func nextInertAncestor(n dom.Node) dom.Node {
	if IsUANode(n) {
		if host := Outer(n); host != n {
			return host
		}
	}

	return n.Parent()
}

func (d *Document) topModal() dom.Element {
	for _, modal := range slices.Backward(d.modals) {
		if modal.IsConnected() {
			return modal
		}
	}

	return nil
}

// overlaysAbove lists the overlays stacked after modal. A modal outside the
// overlay list has none above it.
func (d *Document) overlaysAbove(modal dom.Element) []dom.Element {
	if modal == nil {
		return nil
	}

	index := slices.IndexFunc(d.overlays, func(o OverlayRecord) bool {
		return o.el == modal
	})
	if index < 0 {
		return nil
	}

	above := make([]dom.Element, 0, len(d.overlays)-index-1)
	for _, record := range d.overlays[index+1:] {
		above = append(above, record.el)
	}

	return above
}

// blurIfInert releases focus when the focused element became inert.
func blurIfInert(owner dom.Document) {
	d, ok := owner.(*Document)
	if !ok || d.runtime == nil || d.activeElement == nil {
		return
	}

	if IsInert(d.activeElement) {
		d.runtime.FocusLeaving(d.activeElement)
	}
}
