package kitex

import "github.com/masterkeysrd/kite/core/scheduler"

// HostNode is a host-owned reference.
type HostNode = any

// Host binds a root to a rendering port.
type Host interface {
	// Scheduler returns the root's loop scheduler to any goroutine, or nil for inline hosts.
	Scheduler() scheduler.Scheduler
	// SameNode compares host identities, including nil, on the host loop.
	SameNode(a, b HostNode) bool
	// ReleaseNode releases a detached subtree on the host loop.
	ReleaseNode(node HostNode)
	// IsClosed reports on the host loop whether rendering must stop.
	IsClosed() bool
	// NodeID returns the public ID or an empty string on the inspection thread.
	NodeID(node HostNode) string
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
	return n != nil && p.node != nil && p.same(p.root.host.ParentOf(n), p.node)
}

func (p hostParent) same(a, b HostNode) bool {
	return p.root.host.SameNode(a, b)
}

func (p hostParent) remove(n HostNode) {
	if !p.contains(n) {
		return
	}
	p.root.host.RemoveChild(p.node, n)
	p.root.host.ReleaseNode(n)
}

func (p hostParent) closed() bool { return p.root.host.IsClosed() }

// NewHostElement defines an element constructor with a props-independent factory.
func NewHostElement[P any](
	tag string,
	create func(Host) HostNode,
	update func(HostNode, *P, *P),
) func(P, ...Node) Node {
	return NewHostContainer(tag, func(h Host, _ *P) HostNode { return create(h) }, update)
}

// NewHostContainer defines an element constructor. Props are read-only.
func NewHostContainer[P any](
	tag string,
	create func(Host, *P) HostNode,
	update func(HostNode, *P, *P),
) func(P, ...Node) Node {
	keyOf := buildKeyFn[P]()
	return func(props P, children ...Node) Node {
		n := &elementNode[P]{
			tagName: tag, props: props, children: children,
			createHost: create, applyHost: update,
		}
		if keyOf != nil {
			n.key = keyOf(&n.props)
		}
		n.score, n.hasProvider, _ = buildElementInfo(children)
		return trackSource(n, 1)
	}
}
