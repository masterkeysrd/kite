package kitex

import (
	"slices"
	"sync"

	kitelog "github.com/masterkeysrd/kite/core/log"
)

var (
	renderMutex sync.Mutex
	activeRoots = make(map[HostNode]*Root)
)

const flushPassBudget = 10

type dirtyWork interface{ getRoot() *Root }

func (r *Root) enqueue(work dirtyWork) {
	r.flushMu.Lock()
	if r.unmounted.Load() {
		r.flushMu.Unlock()
		return
	}
	if !slices.Contains(r.dirty, work) {
		r.dirty = append(r.dirty, work)
	}
	r.scheduleAndUnlock()
}
func (r *Root) scheduleAndUnlock() {
	schedule := r.flushingDepth == 0 && !r.scheduled
	if schedule {
		r.scheduled = true
	}
	r.flushMu.Unlock()
	if schedule {
		r.host.Schedule(r.flushTask)
	}
}
func (r *Root) flush() {
	r.flushMu.Lock()
	r.scheduled = false
	if r.flushingDepth > 0 {
		r.flushMu.Unlock()
		return
	}
	budget := flushPassBudget
	if r.pending {
		budget++
	}
	r.flushingDepth++
	r.flushMu.Unlock()
	r.flushEffects()
	r.finishFlush(budget)
}
func (r *Root) finishFlush(budget int) {
	released := false
	defer func() {
		if !released {
			r.flushMu.Lock()
			r.flushingDepth--
			r.flushMu.Unlock()
		}
	}()
	for range budget {
		if !r.runDirtyBatch() {
			released = true
			return
		}
		r.afterCommit()
	}
	released = true
	r.yieldFlush()
}
func (r *Root) yieldFlush() {
	r.flushMu.Lock()
	r.flushingDepth--
	if !r.pending && len(r.dirty) == 0 || r.host.Scheduler() == nil {
		r.flushMu.Unlock()
		return
	}
	r.scheduleAndUnlock()
}
func (r *Root) unlockAndClean() {
	cleanups := r.cleanups
	r.cleanups = nil
	renderMutex.Unlock()
	for _, cleanup := range cleanups {
		cleanup()
	}
}
func (r *Root) runDirtyBatch() bool {
	renderMutex.Lock()
	defer r.unlockAndClean()
	batch, ok := r.takeBatch()
	if !ok {
		return false
	}
	if batch.pending && !r.unmounted.Load() {
		r.reconcileTree(batch.next)
	}
	for _, work := range batch.dirty {
		switch item := work.(type) {
		case *boundaryFailure:
			item.flush()
		case *componentState:
			item.flush()
		}
	}
	clear(batch.dirty)
	return true
}

type renderBatch struct {
	next    Node
	pending bool
	dirty   []dirtyWork
}

func (r *Root) takeBatch() (renderBatch, bool) {
	r.flushMu.Lock()
	defer r.flushMu.Unlock()
	if !r.pending && len(r.dirty) == 0 {
		r.flushingDepth--
		return renderBatch{}, false
	}
	b := renderBatch{r.next, r.pending, r.dirty}
	r.next, r.pending = nil, false
	r.dirty, r.buffer = r.buffer[:0], r.dirty
	return b, true
}
func (c *componentState) flush() {
	i := c.mount
	if i == nil || !c.dirty.Load() || i.host.closed() {
		return
	}
	err, stack := catchRender(func() {
		if len(c.contexts.states) > 0 {
			defer restoreContexts(captureContexts())
			restoreContexts(c.contexts)
		}
		i.apply(i.node)
		i.refreshParents()
	})
	if err != nil {
		handleDirtyPanic(i, err, stack)
	}
}

// RenderWithHost synchronously renders through the root associated with container.
func RenderWithHost(root Node, host Host, container HostNode) {
	if container == nil {
		return
	}
	renderMutex.Lock()
	r := activeRoots[container]
	if r == nil && root == nil {
		renderMutex.Unlock()
		return
	}
	if r == nil {
		r = CreateRoot(host, container)
		r.closeWithTerminal = true
		activeRoots[container] = r
	}
	renderMutex.Unlock()
	r.flushMu.Lock()
	r.next, r.pending = root, true
	r.flushMu.Unlock()
	r.flush()
}
func (r *Root) clearTree() {
	renderMutex.Lock()
	defer r.unlockAndClean()
	r.clearTreeLocked()
}
func (r *Root) clearTreeLocked() {
	if activeRoots[r.container] == r {
		delete(activeRoots, r.container)
	}
	if r.tree != nil {
		r.tree.remove()
		r.tree = nil
	}
}
func (r *Root) reconcileTree(next Node) {
	if next == nil {
		r.clearTreeLocked()
		return
	}
	p := hostParent{r, r.container}
	if p.closed() {
		return
	}
	r.prepareContainer()
	activeRoots[r.container] = r
	if r.tree != nil && !r.tree.matches(next) {
		r.tree.remove()
		r.tree = nil
	}
	if r.tree == nil {
		r.tree = newInstance(nil, p)
	}
	r.tree.apply(next)
}
func (r *Root) prepareContainer() {
	if h, ok := r.host.(interface{ PrepareRoot(func()) }); ok {
		var closeRoot func()
		if r.closeWithTerminal {
			closeRoot = r.Unmount
			r.closeWithTerminal = false
		}
		h.PrepareRoot(closeRoot)
	}
}

type instance struct {
	parent    *instance
	host      hostParent
	node      Node
	ref       HostNode
	children  []*instance
	single    [1]*instance
	scratch   []*instance
	keyed     map[string]int
	slot      int
	component *componentState
	entry     any
	boundary  *boundaryState
}

var instances = sync.Pool{New: func() any { return new(instance) }}

func newInstance(parent *instance, p hostParent) *instance {
	i := instances.Get().(*instance)
	i.parent, i.host = parent, p
	i.children = i.single[:0]
	return i
}
func (i *instance) matches(n Node) bool {
	if n == nil || i.node == nil || n.Key() != i.node.Key() {
		return false
	}
	if n.(nodeInternal).sameType(i.node) {
		return true
	}
	if EnableDevMode && n.Key() == "" {
		kitelog.Warn("Keyless type mismatch replacement detected",
			"oldTag", i.node.TagName(), "newTag", n.TagName())
		if i.parent != nil {
			kitelog.Warn("Keyless node shifting detected")
		}
	}
	return false
}
func (i *instance) apply(n Node) {
	old := i.node
	if old == n && (i.component == nil || !i.component.dirty.Load()) {
		return
	}
	i.node = n
	switch d := n.(type) {
	case *textNode:
		if old == nil {
			i.ref = i.host.root.host.NewText(d.content)
			i.insert(nil)
		} else if old.(*textNode).content != d.content {
			i.host.root.host.SetText(i.ref, d.content)
		}
	case hostElement:
		if old == nil {
			i.ref = d.create(i.host.root.host)
		}
		if i.ref == nil {
			return
		}
		d.apply(i.ref, old)
		i.reconcileChildren(d.Children())
		setter := d.hostRef()
		if old != nil {
			if prev, ok := old.(hostElement).hostRef().(hostRefSetter); ok {
				if prev == setter {
					return
				}
				prev.clearHostRef(i.ref)
			}
		}
		if setter != nil {
			setter.SetHostRef(i.ref)
		}
		if old == nil {
			i.insert(nil)
		}
	case componentDefinition:
		if old == nil {
			c := &componentState{owner: i.host.root, mount: i, contexts: captureContexts()}
			c.ref.node = c
			i.component = c
		}
		i.component.update(d, old)
		i.refresh()
	case providerDescriptor:
		d.enter(i, old)
		defer d.leave()
		i.reconcileChildren(d.Children())
	case *ErrorBoundaryNode:
		if old == nil {
			i.boundary = &boundaryState{mount: i, contexts: captureContexts()}
		}
		i.boundary.update(old)
	default:
		i.reconcileChildren(n.Children())
	}
}
func (i *instance) refresh() {
	if c := i.component; c != nil {
		first := i.first()
		c.ref.mu.Lock()
		c.ref.host = first
		c.ref.mu.Unlock()
	}
}
func (i *instance) refreshParents() {
	for p := i.parent; p != nil && p.ref == nil; p = p.parent {
		p.refresh()
	}
}
func (i *instance) first() HostNode {
	if i == nil {
		return nil
	}
	if i.ref != nil {
		return i.ref
	}
	for _, child := range i.children {
		if n := child.first(); n != nil {
			return n
		}
	}
	return nil
}
func (i *instance) anchor() HostNode {
	for p := i.parent; p != nil; i, p = p, p.parent {
		for _, s := range p.children[i.slot+1:] {
			if n := s.first(); i.host.contains(n) {
				return n
			}
		}
		if p.ref != nil {
			break
		}
	}
	return nil
}
func (i *instance) insert(before HostNode) {
	if before == nil {
		i.host.root.host.AppendChild(i.host.node, i.ref)
		return
	}
	i.host.root.host.InsertBefore(i.host.node, i.ref, before)
}
func (i *instance) place(before HostNode) HostNode {
	if i == nil {
		return before
	}
	if i.ref != nil {
		h := i.host
		if h.contains(i.ref) && !h.same(h.root.host.NextSiblingOf(i.ref), before) {
			i.insert(before)
		}
		if h.contains(i.ref) {
			return i.ref
		}
		return before
	}
	for _, child := range slices.Backward(i.children) {
		before = child.place(before)
	}
	return before
}
func (i *instance) reconcileChildren(nodes []Node) {
	p := i.host
	if i.ref != nil {
		p.node = i.ref
	}
	changed := len(nodes) != len(i.children)
	if !changed {
		for k, n := range nodes {
			child := i.children[k]
			if n == nil && child == nil {
				continue
			}
			if child == nil || !child.matches(n) {
				changed = true
				break
			}
		}
	}
	if changed {
		i.matchChildren(nodes, p)
	}
	for k, child := range i.children {
		if child == nil {
			continue
		}
		prev := child.first()
		child.apply(nodes[k])
		if !changed && !p.same(prev, child.first()) {
			changed = true
		}
	}
	if changed {
		var before HostNode
		if i.ref == nil {
			before = i.anchor()
		}
		for _, child := range slices.Backward(i.children) {
			before = child.place(before)
		}
	}
}
func (i *instance) matchChildren(nodes []Node, p hostParent) {
	old := i.children
	if len(old) == 0 {
		i.children = append(old, make([]*instance, len(nodes))...)
	} else {
		clear(i.keyed)
		for k, c := range old {
			if c != nil && c.node.Key() != "" {
				if i.keyed == nil {
					i.keyed = make(map[string]int, len(old))
				}
				i.keyed[c.node.Key()] = k
			}
		}
		i.children = append(i.scratch[:0], make([]*instance, len(nodes))...)
		i.scratch = old[:0]
	}
	if len(old) != len(nodes) {
		matchEdges(old, nodes, i.children)
	}
	for k, n := range nodes {
		if n == nil || i.children[k] != nil {
			continue
		}
		idx := k
		if key := n.Key(); key != "" {
			if pos, ok := i.keyed[key]; ok {
				idx = pos
			}
		}
		var child *instance
		if idx < len(old) && old[idx] != nil && old[idx].matches(n) {
			child = old[idx]
			old[idx] = nil
		} else {
			child = newInstance(i, p)
		}
		child.slot = k
		i.children[k] = child
	}
	for _, c := range old {
		if c != nil {
			c.remove()
		}
	}
	clear(old)
	clear(i.keyed)
}
func matchEdges(old []*instance, nodes []Node, out []*instance) {
	keep := func(from, to int) bool {
		child := old[from]
		if child == nil || !child.matches(nodes[to]) {
			return false
		}
		child.slot = to
		out[to], old[from] = child, nil
		return true
	}
	start := 0
	for start < min(len(old), len(nodes)) && keep(start, start) {
		start++
	}
	from, to := len(old)-1, len(nodes)-1
	for from >= start && to >= start && keep(from, to) {
		from--
		to--
	}
}

func (i *instance) remove() {
	if i.ref != nil {
		i.host.remove(i.ref)
	} else {
		for k, c := range i.children {
			if c != nil {
				c.remove()
				i.children[k] = nil
			}
		}
	}
	i.dispose()
}
func (i *instance) dispose() {
	if i.component != nil {
		i.component.destroy()
	}
	if i.boundary != nil {
		i.boundary.invalidate()
	}
	for _, c := range i.children {
		if c != nil {
			c.dispose()
		}
	}
	if el, ok := i.node.(hostElement); ok {
		if setter, ok := el.hostRef().(hostRefSetter); ok {
			setter.clearHostRef(i.ref)
		}
	}
	*i = instance{}
	instances.Put(i)
}
