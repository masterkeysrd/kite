package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
)

func NewHost(container dom.Element) kitex.Host {
	return domHost{container: container}
}

type domHost struct {
	container dom.Element
}

func (h domHost) Document() dom.Document {
	return h.container.OwnerDocument()
}

var _ kitex.Host = domHost{}

func (domHost) AppendChild(p, n kitex.HostNode) {
	p.(dom.Node).AppendChild(n.(dom.Node))
}

func (domHost) InsertBefore(p, n, before kitex.HostNode) {
	anchor, _ := before.(dom.Node)
	p.(dom.Node).InsertBefore(n.(dom.Node), anchor)
}

func (domHost) RemoveChild(p, n kitex.HostNode) {
	p.(dom.Node).RemoveChild(n.(dom.Node))
}

func (domHost) ParentOf(n kitex.HostNode) kitex.HostNode {
	return n.(dom.Node).Parent()
}

func (domHost) NextSiblingOf(n kitex.HostNode) kitex.HostNode {
	return n.(dom.Node).NextSibling()
}

func (h domHost) Scheduler() scheduler.Scheduler {
	if host := terminal.FromDocument(h.Document()); host != nil {
		return host.Scheduler()
	}
	return nil
}

func (h domHost) Schedule(fn func()) {
	if s := h.Scheduler(); s != nil {
		s.QueueMacrotask(fn)
		return
	}
	fn()
}

func unwrapNode(n dom.Node) dom.Node {
	if n == nil {
		return nil
	}
	curr := n
	for {
		if u := internaldom.Unwrap(curr); u != nil && u != curr {
			curr = u
		} else {
			break
		}
	}
	return curr
}

func (domHost) SameNode(a, b kitex.HostNode) bool {
	x, _ := a.(dom.Node)
	y, _ := b.(dom.Node)
	return unwrapNode(x) == unwrapNode(y)
}

// ReleaseNode drops subscriptions owned by a detached subtree.
func (domHost) ReleaseNode(n kitex.HostNode) {
	ClearAllSubscriptions(n.(dom.Node))
}

// NewText creates a detached text node for this document.
func (h domHost) NewText(s string) kitex.HostNode {
	return element.NewText(h.Document(), s)
}

// IsClosed reports whether the terminal rejects further work.
func (h domHost) IsClosed() bool {
	term := terminal.FromDocument(h.Document())
	return term != nil && term.IsClosed()
}

// NodeID returns the public element ID, or an empty string for text.
func (domHost) NodeID(n kitex.HostNode) string {
	if el, ok := n.(dom.Element); ok {
		return el.ID()
	}
	return ""
}

func (domHost) PushFocusScope(node kitex.HostNode) func() {
	el, ok := node.(dom.Element)
	if !ok {
		return nil
	}
	doc := el.OwnerDocument()
	if doc == nil {
		return nil
	}
	var rawEl dom.Node = el
	for {
		if unwrapped := internaldom.Unwrap(rawEl); unwrapped != nil {
			rawEl = unwrapped
		} else {
			break
		}
	}

	domEl := rawEl.(dom.Element)
	scope := &focus.Scope{
		Root:      domEl,
		Autofocus: domEl,
	}
	doc.PushScope(scope)

	return func() {
		doc.PopScope()
	}
}

func (domHost) SetText(n kitex.HostNode, s string) {
	n.(*element.TextElement).SetData(s)
}
