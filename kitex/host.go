package kitex

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/terminal"
)

type HostNode any

type Host interface {
	AppendChild(parent, child HostNode)
	InsertBefore(parent, child, before HostNode)
	RemoveChild(parent, child HostNode)
	ParentOf(node HostNode) HostNode
	NextSiblingOf(node HostNode) HostNode
	Schedule(fn func())
}

type domHost struct {
	container     dom.Element
	standaloneDoc dom.Document
}

func (h domHost) document() dom.Document {
	if h.container != nil {
		return h.container.OwnerDocument()
	}
	return h.standaloneDoc
}

var _ Host = domHost{}

func (domHost) AppendChild(p, n HostNode) { p.(dom.Node).AppendChild(n.(dom.Node)) }

func (domHost) InsertBefore(p, n, before HostNode) {
	anchor, _ := before.(dom.Node)
	p.(dom.Node).InsertBefore(n.(dom.Node), anchor)
}

func (domHost) RemoveChild(p, n HostNode) { p.(dom.Node).RemoveChild(n.(dom.Node)) }

func (domHost) ParentOf(n HostNode) HostNode { return n.(dom.Node).Parent() }

func (domHost) NextSiblingOf(n HostNode) HostNode { return n.(dom.Node).NextSibling() }

func (h domHost) scheduler() terminal.Scheduler {
	if doc := h.document(); doc != nil && terminal.FromDocument(doc) != nil {
		return terminal.FromDocument(doc).Scheduler()
	}
	return nil
}

func (h domHost) Schedule(fn func()) {
	if s := h.scheduler(); s != nil {
		s.QueueMacrotask(fn)
		return
	}
	fn()
}

type hostParent struct {
	root *Root
	node HostNode
}

func (p hostParent) contains(n HostNode) bool {
	if n == nil || p.node == nil {
		return false
	}
	parent := p.root.host.ParentOf(n)
	if _, ok := p.root.host.(domHost); ok {
		d, _ := parent.(dom.Node)
		return unwrapNode(d) == unwrapNode(p.node.(dom.Node))
	}
	return parent == p.node
}

func (p hostParent) remove(n HostNode) { p.root.host.RemoveChild(p.node, n) }

func (p hostParent) mount(n Node) []HostNode { return n.(nodeInternal).mountHost(p) }

func (p hostParent) document() dom.Document {
	if h, ok := p.root.host.(domHost); ok {
		return h.document()
	}
	return nil
}

func standaloneParent(doc dom.Document) hostParent {
	return hostParent{root: &Root{host: domHost{standaloneDoc: doc}}}
}

func domNodes(nodes []HostNode) []dom.Node {
	if nodes == nil {
		return nil
	}
	out := make([]dom.Node, len(nodes))
	for i, n := range nodes {
		out[i], _ = n.(dom.Node)
	}
	return out
}

func hostNodes(nodes []dom.Node) []HostNode {
	if nodes == nil {
		return nil
	}
	out := make([]HostNode, len(nodes))
	for i, n := range nodes {
		out[i] = n
	}
	return out
}

func clearHostSubscriptions(n HostNode) {
	if el, ok := n.(dom.Node); ok {
		ClearAllSubscriptions(el)
	}
}

func NewHostElement[P any](tag string, instantiate func(Host) HostNode, update func(HostNode, *P, *P)) func(P, ...Node) Node {
	keyOf := buildKeyFn[P]()
	return func(props P, children ...Node) Node {
		var key string
		if keyOf != nil {
			key = keyOf(&props)
		}
		score, provider, direct := buildElementInfo(children)
		return &elementNode[P]{
			tagName: tag, props: props, key: key, children: children,
			createHost: instantiate, applyHost: update,
			score: score, hasProvider: provider, hasDirectP: direct,
		}
	}
}
