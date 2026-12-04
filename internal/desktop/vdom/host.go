package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/desktop/element"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/kitex"
)

func NewHost(container dom.Element) kitex.Host {
	return domHost{container: container}
}

type domHost struct {
	container     dom.Element
	standaloneDoc dom.Document
}

func (h domHost) Document() dom.Document {
	if h.container != nil {
		return h.container.OwnerDocument()
	}
	return h.standaloneDoc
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

func (h domHost) Scheduler() promise.Scheduler {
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

func (h domHost) PrepareRoot(onClose func()) {
	host := hostFor(h.Document())
	if host == nil {
		return
	}

	sched := host.Scheduler()
	promise.SetScheduler(sched)
	kitex.SetScheduler(sched)
	host.OnClose(func() {
		kitex.ClearScheduler(sched)
		promise.ClearSchedulerIf(sched)
	})
	if onClose != nil {
		host.OnClose(onClose)
	}
}

type runtimeHost interface {
	Scheduler() scheduler.Scheduler
	IsClosed() bool
	OnClose(func())
}

func hostFor(d dom.Document) runtimeHost {
	host, _ := dom.HostAs[runtimeHost](d)
	return host
}

func Instantiate(n kitex.Node, doc dom.Document) []dom.Node {
	refs := kitex.Instantiate(domHost{standaloneDoc: doc}, n)
	out := make([]dom.Node, len(refs))
	for i, ref := range refs {
		out[i] = ref.(dom.Node)
	}
	return out
}

func Update(n kitex.Node, els []dom.Node, old kitex.Node) {
	refs := make([]kitex.HostNode, len(els))
	for i, el := range els {
		refs[i] = el
	}
	kitex.Update(n, refs, old)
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
