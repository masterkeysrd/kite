package kitex

import "runtime/debug"

// ErrorBoundaryProps configures an ErrorBoundary.
type ErrorBoundaryProps struct {
	// Key identifies the boundary among its siblings.
	Key string
	// Fallback renders replacement UI until reset.
	Fallback func(err any, reset func()) Node
	// OnError receives a panic and its stack.
	OnError func(err any, stack []byte)
	// ResetKeys trigger a retry on change.
	ResetKeys []any
}

// ErrorBoundary renders a fallback when a descendant panics.
func ErrorBoundary(props ErrorBoundaryProps, children ...Node) Node {
	return &ErrorBoundaryNode{fragmentNode: fragmentNode{children: children}, props: props}
}

// ErrorBoundaryNode describes a boundary without a host element.
type ErrorBoundaryNode struct {
	fragmentNode
	props ErrorBoundaryProps
}

var _ Node = (*ErrorBoundaryNode)(nil)
var _ nodeInternal = (*ErrorBoundaryNode)(nil)

// Key identifies the boundary among its siblings.
func (b *ErrorBoundaryNode) Key() string { return b.props.Key }

// Props returns the declared configuration.
func (b *ErrorBoundaryNode) Props() any { return b.props }

// TagName identifies a boundary.
func (b *ErrorBoundaryNode) TagName() string        { return "#error-boundary" }
func (b *ErrorBoundaryNode) sameType(old Node) bool { _, ok := old.(*ErrorBoundaryNode); return ok }

type boundaryState struct {
	mount    *instance
	contexts contextSnapshot
	failure  *boundaryFailure
}
type boundaryFailure struct {
	owner *boundaryState
	root  *Root
	value any
}

func (f *boundaryFailure) getRoot() *Root { return f.root }
func (f *boundaryFailure) reset()         { f.root.enqueue(f) }
func (f *boundaryFailure) flush() {
	b := f.owner
	if b == nil || b.mount.host.closed() {
		return
	}
	err, stack := catchRender(func() {
		defer restoreContexts(captureContexts())
		restoreContexts(b.contexts)
		b.discard()
		b.update(nil)
		b.mount.refreshParents()
	})
	if err != nil {
		handleDirtyPanic(b.mount, err, stack)
	}
}
func (b *boundaryState) invalidate() {
	if b.failure != nil {
		b.failure.owner = nil
		b.failure = nil
	}
}
func (b *boundaryState) discard() {
	b.invalidate()
	for _, c := range b.mount.children {
		if c != nil {
			c.remove()
		}
	}
	clear(b.mount.children)
	b.mount.children = b.mount.children[:0]
}
func (b *boundaryState) update(old Node) {
	n := b.mount.node.(*ErrorBoundaryNode)
	if b.failure != nil {
		if depsEqual(old.(*ErrorBoundaryNode).props.ResetKeys, n.props.ResetKeys) {
			b.fallback()
			return
		}
		b.discard()
	}
	err, stack := catchRender(func() { b.mount.reconcileChildren(n.children) })
	if err != nil {
		b.fail(err, stack)
	}
}
func (b *boundaryState) fail(err any, stack []byte) {
	b.discard()
	b.failure = &boundaryFailure{owner: b, root: b.mount.host.root, value: err}
	if report := b.mount.node.(*ErrorBoundaryNode).props.OnError; report != nil {
		report(err, stack)
	}
	b.fallback()
}
func (b *boundaryState) fallback() {
	child := Empty()
	if fallback := b.mount.node.(*ErrorBoundaryNode).props.Fallback; fallback != nil {
		child = fallback(b.failure.value, b.failure.reset)
	}
	b.mount.reconcileChildren([]Node{child})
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
func handleDirtyPanic(i *instance, err any, stack []byte) {
	for p := i.parent; p != nil; p = p.parent {
		b := p.boundary
		if b == nil || b.failure != nil {
			continue
		}
		err, stack = catchRender(func() {
			defer restoreContexts(captureContexts())
			restoreContexts(b.contexts)
			b.fail(err, stack)
			p.refreshParents()
		})
		if err == nil {
			return
		}
	}
	panic(err)
}
