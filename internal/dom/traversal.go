package dom

import (
	"iter"

	"github.com/masterkeysrd/kite/core/dom"
)

type parentNode struct{ BaseNode }

var _ dom.ParentNode = (*parentNode)(nil)

// Children iterates direct public element children.
func (p *parentNode) Children() iter.Seq[dom.Element] {
	p.assertInTask()

	return func(yield func(dom.Element) bool) {
		p.assertInTask()
		if p.inUASubtree {
			return
		}

		for n := range p.ChildNodes() {
			if el, ok := n.(dom.Element); ok && !IsUANode(el) && !yield(el) {
				return
			}
		}
	}
}

// ChildElementCount counts direct public element children.
func (p *parentNode) ChildElementCount() int {
	count := 0
	for range p.Children() {
		count++
	}

	return count
}

// FirstElementChild returns the first public element child, if present.
func (p *parentNode) FirstElementChild() dom.Element {
	p.assertInTask()

	return siblingElement(p.firstChild, true)
}

// LastElementChild returns the last public element child, if present.
func (p *parentNode) LastElementChild() dom.Element {
	p.assertInTask()

	return siblingElement(p.lastChild, false)
}

// NextElementSibling skips text on the way to the next public element.
func (b *BaseNode) NextElementSibling() dom.Element {
	b.assertInTask()

	return siblingElement(b.next, true)
}

// PreviousElementSibling returns the preceding public element or nil.
func (b *BaseNode) PreviousElementSibling() dom.Element {
	b.assertInTask()

	return siblingElement(b.prev, false)
}

func siblingElement(n dom.Node, forward bool) dom.Element {
	for n != nil && !IsUANode(n) {
		if el, ok := n.(dom.Element); ok {
			return el
		}
		if forward {
			n = n.NextSibling()
		} else {
			n = n.PreviousSibling()
		}
	}

	return nil
}
