package kitex

import (
	"runtime/debug"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/terminal"
)

// ErrorBoundaryProps configures an ErrorBoundary.
type ErrorBoundaryProps struct {
	Key       string
	Fallback  func(err any, reset func()) Node
	OnError   func(err any, stack []byte)
	ResetKeys []any
}

// ErrorBoundary catches render/reconciliation panics in its child subtree
// and renders Fallback in place of the failed subtree.
func ErrorBoundary(props ErrorBoundaryProps, children ...Node) Node {
	return &ErrorBoundaryNode{
		fragmentNode: fragmentNode{children: children},
		props:        props,
		content:      children,
	}
}

// ErrorBoundaryNode represents a keyed boundary without introducing a DOM element.
type ErrorBoundaryNode struct {
	fragmentNode
	props    ErrorBoundaryProps
	content  []Node
	failure  *boundaryFailure
	contexts contextSnapshot
}

var _ Node = (*ErrorBoundaryNode)(nil)
var _ nodeInternal = (*ErrorBoundaryNode)(nil)
var _ passthroughNode = (*ErrorBoundaryNode)(nil)

type boundaryFailure struct {
	value  any
	owner  *ErrorBoundaryNode
	parent hostParent
}

var _ dirtyWork = (*boundaryFailure)(nil)

func (f *boundaryFailure) getRoot() *Root { return f.parent.root }

func (f *boundaryFailure) reset() {
	if f.parent.root == nil {
		return
	}
	f.parent.root.enqueue(f)
}

func (f *boundaryFailure) flush() {
	b := f.owner
	if b == nil || b.domParent.node == nil {
		return
	}
	if doc := b.domParent.document(); doc != nil {
		if term := terminal.FromDocument(doc); term != nil && term.IsClosed() {
			return
		}
	}
	err, stack := catchRender(func() {
		prev := captureContexts()
		defer restoreContexts(prev)
		restoreContexts(b.contexts)

		b.retry(resolveDOMAnchor(b, b.domParent, b.refs))
		updateAncestorRefs(b)
	})
	if err != nil {
		handleDirtyPanic(b, err, stack)
	}
}

// Key identifies the boundary among siblings.
func (b *ErrorBoundaryNode) Key() string { return b.props.Key }

// Props returns the current boundary configuration.
func (b *ErrorBoundaryNode) Props() any { return b.props }

// TagName identifies this structural node to the reconciler.
func (b *ErrorBoundaryNode) TagName() string { return "#error-boundary" }

// Instantiate mounts the children or, on failure, the fallback.
func (b *ErrorBoundaryNode) Instantiate(doc dom.Document) []dom.Node {
	return domNodes(b.mountHost(standaloneParent(doc)))
}

func (b *ErrorBoundaryNode) mountHost(parent hostParent) []HostNode {
	b.domParent = parent
	b.contexts = captureContexts()
	b.children = b.content
	err, stack := catchRender(func() { b.mount(parent) })
	if err != nil {
		b.fail(err, stack)
		b.mount(parent)
	}
	return b.refs
}

func (b *ErrorBoundaryNode) mount(parent hostParent) {
	b.refs = nil
	for _, n := range b.children {
		if n != nil {
			bindChild(n, b.domParent, b)
			b.refs = append(b.refs, parent.mount(n)...)
		}
	}
}

// Update reconciles the active branch with a previous boundary.
func (b *ErrorBoundaryNode) Update(els []dom.Node, old Node) { b.updateHost(hostNodes(els), old) }

func (b *ErrorBoundaryNode) updateHost(els []HostNode, old Node) {
	prev := old.(*ErrorBoundaryNode)
	b.update(prev, findNextVDOMSiblingDOMNode(prev, prev.domParent))
}

func (b *ErrorBoundaryNode) update(old *ErrorBoundaryNode, anchor HostNode) {
	b.contexts = captureContexts()
	b.refs = old.refs
	b.domParent = old.domParent
	if len(b.refs) > 0 {
		anchor = b.domParent.root.host.NextSiblingOf(b.refs[len(b.refs)-1])
	}

	b.failure = old.failure
	if b.failure != nil {
		b.failure.owner = b
		if !depsEqual(old.props.ResetKeys, b.props.ResetKeys) {
			b.children = old.children
			b.retry(anchor)
			return
		}
		b.selectFallback()
	} else {
		b.children = b.content
	}

	update := func() {
		for _, child := range b.children {
			bindChild(child, b.domParent, b)
		}
		reconcileChildren(b.domParent, old, b, old.children, b.children, anchor)
		b.refs = collectChildrenRealNodes(b.children)
	}
	if b.failure != nil {
		update()
		return
	}
	if err, stack := catchRender(update); err != nil {
		old.discard()
		b.fail(err, stack)
		b.insert(anchor)
	}
}

func (b *ErrorBoundaryNode) discard() {
	for _, n := range b.children {
		discardBranch(n, b.domParent)
	}
	b.refs = nil
}

func discardBranch(n Node, parent hostParent) {
	detachBranch(n, parent)
	destroyNode(n)
}

func detachBranch(n Node, parent hostParent) {
	if n == nil {
		return
	}
	if ni, ok := n.(nodeInternal); ok {
		for _, real := range ni.realNodes() {
			if real == nil {
				continue
			}
			if parent.contains(real) {
				parent.remove(real)
			}
			clearHostSubscriptions(real)
		}
	}
	for _, child := range n.Children() {
		detachBranch(child, parent)
	}
}

func (b *ErrorBoundaryNode) selectFallback() {
	n := Empty()
	if b.props.Fallback != nil {
		n = b.props.Fallback(b.failure.value, b.failure.reset)
	}
	b.children = []Node{n}
}

func (b *ErrorBoundaryNode) fail(err any, stack []byte) {
	b.discard()
	b.children = nil

	f := &boundaryFailure{value: err, owner: b, parent: b.domParent}

	b.failure = f

	if b.props.OnError != nil {
		b.props.OnError(err, stack)
	}
	b.selectFallback()
}

func (b *ErrorBoundaryNode) insert(anchor HostNode) {
	b.mount(b.domParent)
	for _, r := range b.refs {
		safeInsertBefore(b.domParent, r, anchor)
	}
}

func (b *ErrorBoundaryNode) retry(anchor HostNode) {
	b.failure.owner = nil
	b.failure = nil
	b.discard()

	b.children = b.content
	if err, stack := catchRender(func() { b.insert(anchor) }); err != nil {
		b.fail(err, stack)
		b.insert(anchor)
	}
}

// Release invalidates outstanding retry callbacks.
func (b *ErrorBoundaryNode) Release() {
	if b.failure != nil && b.failure.owner == b {
		b.failure.owner = nil
	}
	b.failure = nil
	b.fragmentNode.Release()
}

func catchRender(fn func()) (err any, stack []byte) {
	defer func() {
		if err = recover(); err != nil {
			stack = debug.Stack()
		}
	}()
	fn()
	return
}

func handleDirtyPanic(node Node, err any, stack []byte) {
	for p := getVDOMParent(node); p != nil; p = getVDOMParent(p) {
		b, ok := p.(*ErrorBoundaryNode)
		if !ok || b.failure != nil {
			continue
		}

		err, stack = catchRender(func() {
			prev := captureContexts()
			defer restoreContexts(prev)
			restoreContexts(b.contexts)

			anchor := resolveDOMAnchor(b, b.domParent, b.refs)
			b.fail(err, stack)
			b.insert(anchor)
			updateAncestorRefs(b)
		})
		if err == nil {
			return
		}
	}
	panic(err)
}
