package kitex

import "sync"

type HostNode = any

type Host interface {
	NewText(string) HostNode
	SetText(HostNode, string)
	AppendChild(parent, child HostNode)
	InsertBefore(parent, child, before HostNode)
	RemoveChild(parent, child HostNode)
	ParentOf(node HostNode) HostNode
	NextSiblingOf(node HostNode) HostNode
	Schedule(fn func())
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
	if h, ok := p.root.host.(interface{ SameNode(HostNode, HostNode) bool }); ok {
		return h.SameNode(parent, p.node)
	}
	return parent == p.node
}

func (p hostParent) remove(n HostNode) { p.root.host.RemoveChild(p.node, n) }

func (p hostParent) mount(n Node) []HostNode { return n.(nodeInternal).mountHost(p) }

func (p hostParent) release(n HostNode) {
	if h, ok := p.root.host.(interface{ ReleaseNode(HostNode) }); ok {
		h.ReleaseNode(n)
	}
}
func (p hostParent) closed() bool {
	h, ok := p.root.host.(interface{ IsClosed() bool })
	return ok && h.IsClosed()
}
func Instantiate(host Host, n Node) []HostNode {
	return hostParent{root: CreateRoot(host, nil)}.mount(n)
}
func Update(n Node, refs []HostNode, old Node) { n.(nodeInternal).updateHost(refs, old) }
func NewHostElement[P any](tag string, instantiate func(Host) HostNode, update func(HostNode, *P, *P)) func(P, ...Node) Node {
	return NewHostContainer(tag, func(h Host, _ *P) HostNode { return instantiate(h) }, update)
}

func NewHostContainer[P any](tag string, instantiate func(Host, *P) HostNode, update func(HostNode, *P, *P)) func(P, ...Node) Node {
	pool := &sync.Pool{New: func() any { return new(elementNode[P]) }}
	keyOf := buildKeyFn[P]()
	return func(props P, children ...Node) Node {
		var key string
		if keyOf != nil {
			key = keyOf(&props)
		}
		score, provider, direct := buildElementInfo(children)
		n := pool.Get().(*elementNode[P])
		*n = elementNode[P]{pool: pool,
			tagName: tag, props: props, key: key, children: children,
			createHost: instantiate, applyHost: update,
			score: score, hasProvider: provider, hasDirectP: direct,
		}
		return trackSource(n, 1)
	}
}
