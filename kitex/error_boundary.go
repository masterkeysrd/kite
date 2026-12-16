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
func (b *ErrorBoundaryNode) TagName() string { return "#error-boundary" }

func (b *ErrorBoundaryNode) sameType(old Node) bool {
	_, ok := old.(*ErrorBoundaryNode)
	return ok
}

// boundaryState owns the active branch and its reset token.
type boundaryState struct {
	mount   *instance
	failure *boundaryFailure
}

// boundaryFailure outlives the failed branch so stale retries can be ignored.
type boundaryFailure struct {
	owner *boundaryState
	root  *Root
	value any
}

func (f *boundaryFailure) reset() { f.root.enqueue(f) }

func (f *boundaryFailure) flush() {
	b := f.owner
	if b == nil || b.mount.host.closed() || !b.mount.markPath() {
		return
	}
	err, stack := catchRender(func() {
		b.discard()
		b.update(nil)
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

// discard stages the failed branch for deletion rather than mutating the host.
// Only the replacement branch can contribute updates or effects to commit.
func (b *boundaryState) discard() {
	b.invalidate()
	for _, c := range b.mount.children {
		if c != nil {
			b.mount.drop(c)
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

// staleOutput keeps only host handles after an uncaught panic. No callback
// or subsequent render can accidentally reuse the abandoned instance tree.
type staleOutput struct {
	nodes []HostNode
}

// abortRender invalidates callbacks but leaves the last committed output
// attached until a successful render or explicit unmount can replace it.
func (r *Root) abortRender() {
	if r.stale == nil {
		r.stale = new(staleOutput)
	}
	delete(inspectedRoots, r)
	for _, tree := range [...]*instance{r.retired, r.tree} {
		if tree != nil {
			r.keepOutput(tree)
			tree.dispose()
		}
	}
	r.retired, r.tree = nil, nil
	r.clearRefs()
}

func (r *Root) keepOutput(i *instance) {
	if i == nil || i.committed == nil {
		return
	}
	if i.ref != nil {
		r.stale.nodes = append(r.stale.nodes, i.ref)
		return
	}
	for _, child := range i.deletions {
		r.keepOutput(child)
	}
	for _, child := range i.children {
		r.keepOutput(child)
	}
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

// handleDirtyPanic walks ancestors because a dirty render starts below its
// boundary. A failing fallback must reach an outer boundary, not catch itself.
func handleDirtyPanic(i *instance, err any, stack []byte) {
	for p := i.parent; p != nil; p = p.parent {
		b := p.boundary
		if b == nil || b.failure != nil {
			continue
		}
		err, stack = catchRender(func() { b.fail(err, stack) })
		if err == nil {
			return
		}
	}
	panic(err)
}
