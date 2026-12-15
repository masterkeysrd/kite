package kitex

import (
	"sync"

	"github.com/masterkeysrd/kite/core/scheduler"
)

type HostNode = any

type Host interface {
	// Scheduler returns the root's loop scheduler to any goroutine, or nil for inline hosts.
	Scheduler() scheduler.Scheduler
	// NewText creates a text node on the host loop.
	NewText(string) HostNode
	// SetText replaces a text node's contents on the host loop.
	SetText(HostNode, string)
	// AppendChild attaches a child at the end on the host loop.
	AppendChild(parent, child HostNode)
	// InsertBefore places a child before its sibling on the host loop.
	InsertBefore(parent, child, before HostNode)
	// RemoveChild detaches a child on the host loop.
	RemoveChild(parent, child HostNode)
	// ParentOf returns the parent or nil on the host loop.
	ParentOf(node HostNode) HostNode
	// NextSiblingOf returns the following sibling or nil on the host loop.
	NextSiblingOf(node HostNode) HostNode
	// Schedule accepts work from any goroutine for execution on the host loop.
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
	return p.same(p.root.host.ParentOf(n), p.node)
}

func (p hostParent) same(a, b HostNode) bool {
	if h, ok := p.root.host.(interface{ SameNode(HostNode, HostNode) bool }); ok {
		return h.SameNode(a, b)
	}
	return a == b
}

func (p hostParent) remove(n HostNode) { p.root.host.RemoveChild(p.node, n) }

func (p hostParent) mount(n Node) []HostNode { return n.(nodeInternal).mountHost(p) }

func (p hostParent) release(n HostNode) {
	if first := p.root.firstRef[0]; first != nil && p.same(first, n) {
		p.root.firstRef[0] = nil
	}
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
