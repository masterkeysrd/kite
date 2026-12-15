package kitex

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
)

var EnableDevMode bool

// Node is the public interface representing a Virtual DOM node in the kitex framework.
type Node interface {
	// Children returns the lightweight children of this VDOM node.
	Children() []Node

	// Props returns the raw properties struct or value of this VDOM node.
	Props() any

	// TagName returns the tag name or identifier of this VDOM node type (e.g. "button", "#text").
	TagName() string

	// Key returns the unique key of this node, used for list reconciliation.
	Key() string

	// Release returns the node (and its children) to the object pool.
	// This should only be called by the framework when a virtual tree is discarded.
	Release()
}

// nodeInternal is an unexported interface for internal framework access to the real DOM node.
type nodeInternal interface {
	Node

	mountHost(hostParent) []HostNode
	updateHost([]HostNode, Node)
	realNodes() []HostNode
	setRefs([]HostNode)

	// complexity returns the approximate node-count of the subtree rooted at this
	// node (including itself). It is computed bottom-up at construction time in
	// O(N) and is used by ComponentNode to decide whether memoization is worth
	// the overhead of a reflection-based props comparison.
	complexity() int
	containsProvider() bool
	isProvider() bool
	hasDirectProvider() bool
}

// Ensure compile-time interface compliance.
var (
	_ Node         = (*textNode)(nil)
	_ nodeInternal = (*textNode)(nil)
	_ Node         = (*elementNode[struct{}])(nil)
	_ nodeInternal = (*elementNode[struct{}])(nil)
	_ nodeInternal = (*ComponentNode[struct{}])(nil)
)

// elementNode is the base implementation of Node for element VDOM nodes.
type elementNode[P any] struct {
	pool       *sync.Pool
	vdomParent Node
	tagName    string
	props      P
	children   []Node

	createHost func(Host, *P) HostNode
	applyHost  func(HostNode, *P, *P)

	key  string
	ref  HostNode
	refs []HostNode

	// score is the pre-computed node count of the subtree rooted at this element
	// (1 for self + sum of children's complexity). Set once at construction time.
	score int

	// hasProvider is true if any node in the subtree rooted at this element
	// is a context provider.
	hasProvider bool

	// hasDirectP is true if any direct child is a context provider.
	hasDirectP bool

	declFile string
	declLine int
	instFile string
	instLine int
}

func (n *elementNode[P]) setVDOMParent(parent Node) { n.vdomParent = parent }
func (n *elementNode[P]) getVDOMParent() Node       { return n.vdomParent }

func (n *elementNode[P]) TagName() string  { return n.tagName }
func (n *elementNode[P]) Props() any       { return n.props }
func (n *elementNode[P]) Children() []Node { return n.children }
func (n *elementNode[P]) Key() string      { return n.key }

func (n *elementNode[P]) realNodes() []HostNode {
	return n.refs
}

func (n *elementNode[P]) setRefs(els []HostNode) {
	n.refs = els
	if len(els) > 0 {
		n.ref = els[0]
	}
}

func (n *elementNode[P]) complexity() int         { return n.score }
func (n *elementNode[P]) containsProvider() bool  { return n.hasProvider }
func (n *elementNode[P]) isProvider() bool        { return false }
func (n *elementNode[P]) hasDirectProvider() bool { return n.hasDirectP }

type refCarrier interface {
	HostRef() RefSetter
}

func (n *elementNode[P]) hostRef() RefSetter {
	if carrier, ok := any(&n.props).(refCarrier); ok {
		return carrier.HostRef()
	}
	return nil
}

func (n *elementNode[P]) Release() {
	if setter, ok := n.hostRef().(hostRefSetter); ok {
		setter.clearHostRef(n.ref)
	}
}

func (n *elementNode[P]) getSource() (string, int, string, int) {
	return n.declFile, n.declLine, n.instFile, n.instLine
}

func (n *elementNode[P]) setSource(declFile string, declLine int, instFile string, instLine int) {
	n.declFile = declFile
	n.declLine = declLine
	n.instFile = instFile
	n.instLine = instLine
}

func (n *elementNode[P]) mountHost(parent hostParent) []HostNode {
	n.ref = n.createHost(parent.root.host, &n.props)
	if n.ref != nil && parent.root.firstRef[0] == nil {
		parent.root.firstRef[0] = n.ref
		n.refs = parent.root.firstRef[:]
	} else {
		n.refs = []HostNode{n.ref}
	}
	n.apply(nil)

	parentEl := hostParent{parent.root, n.ref}
	if n.hasDirectP {
		for _, child := range n.children {
			bindChild(child, parentEl, n)
		}

		flatChildren := flattenNodes(n.children, nil, nil)
		for _, childFlat := range flatChildren {
			childReals := instantiateFlat(parentEl, childFlat)
			for _, childReal := range childReals {
				if childReal != nil {
					parent.root.host.AppendChild(n.ref, childReal)
				}
			}
		}
	} else {
		for _, child := range n.children {
			if child != nil {
				bindChild(child, parentEl, n)
				childReals := parentEl.mount(child)
				for _, childReal := range childReals {
					if childReal != nil {
						parent.root.host.AppendChild(n.ref, childReal)
					}
				}
			}
		}
	}

	if setter := n.hostRef(); setter != nil {
		setter.SetHostRef(n.ref)
	}
	return n.refs
}

func (n *elementNode[P]) updateHost(els []HostNode, old Node) {
	n.refs = els
	if len(els) > 0 {
		n.ref = els[0]
	}
	if n.ref == nil {
		return
	}

	var oldProps *P
	oldEl, _ := old.(*elementNode[P])
	if oldEl != nil {
		oldProps = &oldEl.props
	}
	n.apply(oldProps)

	setter := n.hostRef()
	if oldEl != nil {
		if prev, ok := oldEl.hostRef().(hostRefSetter); ok {
			if prev == setter {
				return
			}
			prev.clearHostRef(n.ref)
		}
	}
	if setter != nil {
		setter.SetHostRef(n.ref)
	}
}

// textNode is the implementation of Node for VDOM text leaf nodes.
type textNode struct {
	host    Host
	content string
	ref     HostNode
	refs    []HostNode

	declFile string
	declLine int
	instFile string
	instLine int
}

// complexity for a text leaf is always 1.
func (t *textNode) complexity() int { return 1 }

func (t *textNode) TagName() string  { return "#text" }
func (t *textNode) Props() any       { return t.content }
func (t *textNode) Children() []Node { return nil }
func (t *textNode) Key() string      { return "" }

func (t *textNode) realNodes() []HostNode {
	return t.refs
}

func (t *textNode) setRefs(els []HostNode) {
	t.refs = els
	if len(els) > 0 {
		t.ref = els[0]
	}
}

func (t *textNode) containsProvider() bool  { return false }
func (t *textNode) isProvider() bool        { return false }
func (t *textNode) hasDirectProvider() bool { return false }

func (t *textNode) Release() {}

func (t *textNode) getSource() (string, int, string, int) {
	return t.declFile, t.declLine, t.instFile, t.instLine
}

func (t *textNode) setSource(declFile string, declLine int, instFile string, instLine int) {
	t.declFile = declFile
	t.declLine = declLine
	t.instFile = instFile
	t.instLine = instLine
}

func (t *textNode) mountHost(parent hostParent) []HostNode {
	t.host = parent.root.host
	t.ref = t.host.NewText(t.content)
	t.refs = []HostNode{t.ref}
	return t.refs
}

func (t *textNode) updateHost(els []HostNode, old Node) {
	t.refs = els
	if len(els) > 0 {
		t.ref = els[0]
	}

	previous, ok := old.(*textNode)
	if ok {
		t.host = previous.host
		if previous.content == t.content {
			return
		}
	}
	if t.host != nil && t.ref != nil {
		t.host.SetText(t.ref, t.content)
	}
}

var (
	textNodePool = sync.Pool{
		New: func() any { return &textNode{} },
	}
)

// Text creates a VDOM representation of a text node.
func Text(data string) Node {
	t := textNodePool.Get().(*textNode)
	t.content = data
	return trackSource(t, 1)
}

// Textf creates a VDOM representation of a formatted text node.
func Textf(format string, args ...any) Node {
	t := textNodePool.Get().(*textNode)
	t.content = fmt.Sprintf(format, args...)
	return trackSource(t, 1)
}

type sourceTracker interface {
	getSource() (string, int, string, int)
}

type sourceTrackable interface {
	setSource(declFile string, declLine int, instFile string, instLine int)
}

func trackSource(node Node, skip int) Node {
	if EnableDevMode {
		if st, ok := node.(sourceTrackable); ok {
			var declFile string
			var declLine int
			if _, file, line, ok := runtime.Caller(skip); ok {
				declFile = file
				declLine = line
			}
			var instFile string
			var instLine int
			for i := skip + 1; ; i++ {
				_, file, line, ok := runtime.Caller(i)
				if !ok {
					break
				}
				if !strings.Contains(file, "/kitex/") || strings.HasSuffix(file, "_test.go") {
					instFile = file
					instLine = line
					break
				}
			}
			st.setSource(declFile, declLine, instFile, instLine)
		}
	}
	return node
}

// ReleaseTree recursively releases a virtual DOM tree back to its object pools.
func ReleaseTree(n Node) {
	if n == nil {
		return
	}
	for _, child := range n.Children() {
		ReleaseTree(child)
	}
	n.Release()
	if node, ok := n.(interface{ recycle() }); ok {
		node.recycle()
	}
}

func (n *elementNode[P]) apply(old *P) {
	if n.applyHost != nil {
		n.applyHost(n.ref, old, &n.props)
	}
}

func TrackHostSource(n Node) Node { return trackSource(n, 2) }

func SourceOf(n Node) (string, int, string, int) {
	if st, ok := n.(sourceTracker); ok {
		return st.getSource()
	}
	return "", 0, "", 0
}

func (n *elementNode[P]) recycle() {
	if pool := n.pool; pool != nil {
		*n = elementNode[P]{}
		pool.Put(n)
	}
}
