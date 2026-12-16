package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/gfx/element"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/kitex"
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

var _ kitex.Host = (*domHost)(nil)

func (domHost) AppendChild(parent, child kitex.HostNode) {
	parent.(dom.Node).AppendChild(child.(dom.Node))
}

func (domHost) InsertBefore(parent, child, before kitex.HostNode) {
	anchor, _ := before.(dom.Node)
	parent.(dom.Node).InsertBefore(child.(dom.Node), anchor)
}

func (domHost) RemoveChild(parent, child kitex.HostNode) {
	parent.(dom.Node).RemoveChild(child.(dom.Node))
}

func (domHost) ParentOf(n kitex.HostNode) kitex.HostNode {
	return n.(dom.Node).Parent()
}

func (domHost) NextSiblingOf(n kitex.HostNode) kitex.HostNode {
	return n.(dom.Node).NextSibling()
}

func (h domHost) Scheduler() scheduler.Scheduler {
	if host := hostFor(h.Document()); host != nil {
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

func (domHost) ReleaseNode(n kitex.HostNode) {
	ClearAllSubscriptions(n.(dom.Node))
}

func (h domHost) NewText(s string) kitex.HostNode {
	return element.NewTextNode(h.Document(), s)
}

func (h domHost) IsClosed() bool {
	host := hostFor(h.Document())
	return host != nil && host.IsClosed()
}

// NodeID returns the public element ID, or an empty string for text.
func (domHost) NodeID(n kitex.HostNode) string {
	if el, ok := n.(dom.Element); ok {
		return el.ID()
	}
	return ""
}

type runtimeHost interface {
	// Scheduler returns the window queue to callers on any goroutine.
	Scheduler() scheduler.Scheduler
	// IsClosed reports on the host loop whether the window rejects work.
	IsClosed() bool
}

func hostFor(d dom.Document) runtimeHost {
	host, _ := dom.HostAs[runtimeHost](d)
	return host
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
	scope := &dom.FocusScope{Root: el, Autofocus: el}
	doc.PushScope(scope)

	return func() {
		doc.PopScope()
	}
}

func (domHost) SetText(n kitex.HostNode, s string) {
	n.(dom.TextNode).SetData(s)
}
