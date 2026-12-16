package kitex

import "slices"

// unlockAndClean runs removed layout and passive cleanups synchronously. They
// may schedule more work, so release the tree lock before invoking user code.
func (r *Root) unlockAndClean() {
	cleanups := r.cleanups
	r.cleanups = nil
	renderMutex.Unlock()
	for _, cleanup := range cleanups {
		cleanup()
	}
}

func (r *Root) clearTree() {
	renderMutex.Lock()
	defer r.unlockAndClean()
	r.retired, r.tree = r.tree, nil
	r.commit()
}

// Each pass uses next only until the next pass needs it. This keeps the
// lists sparse without allocating separate links for overlapping work.
type commitList struct {
	first, last *instance
}

func (list *commitList) add(i *instance) {
	if list.last == nil {
		list.first = i
	} else {
		list.last.next = i
	}
	list.last = i
}

// collect finishes deletions before any placement can consult a stale anchor.
func (list *commitList) collect(i *instance) {
	if i.flags&deletion != 0 {
		for _, child := range i.deletions {
			child.remove()
		}
		clear(i.deletions)
		i.deletions = i.deletions[:0]
	}
	if i.flags&childPlacement != 0 {
		for _, child := range i.children {
			if child != nil && child.flags&(placement|childPlacement) != 0 {
				list.collect(child)
			}
		}
	}
	if i.flags&placement != 0 {
		list.add(i)
	}
}

// commit removes obsolete output before choosing anchors. Props see the final
// structure, and ref callbacks see fully updated props and text.
func (r *Root) commit() {
	r.removePreviousOutput()
	if r.tree == nil {
		r.clearRefs()
		delete(inspectedRoots, r)
		return
	}

	if r.tree.flags&(placement|childPlacement) != 0 || r.tree.committed == nil {
		var moves commitList
		moves.collect(r.tree)
		moves.place(r)
	}

	var refs, components commitList
	r.tree.updateHosts(r.host, &refs, &components)
	r.clearRefs()
	for i := refs.first; i != nil; i = i.unlink() {
		i.attachRef()
		i.publish()
	}
	for i := components.first; i != nil; i = i.unlink() {
		i.refresh()
		i.publish()
	}
}

func (r *Root) removePreviousOutput() {
	if r.stale != nil {
		parent := hostParent{r, r.container}
		for _, node := range r.stale.nodes {
			parent.remove(node)
		}
		r.stale = nil
	}
	if r.retired != nil {
		r.retired.remove()
		r.retired = nil
	}
}

func (i *instance) unlink() *instance {
	next := i.next
	i.next = nil
	return next
}

func (list *commitList) place(r *Root) {
	for i := list.first; i != nil; i = i.unlink() {
		// A moving parent places transparent descendants as one branch.
		if i.ref == nil && i.parent != nil && i.parent.flags&placement != 0 {
			continue
		}
		i.placeChildren()
	}
	if r.tree.committed == nil {
		inspectedRoots[r] = struct{}{}
		if r.tree.ref != nil {
			r.tree.insert(nil)
		}
	}
}

// Placement is complete, so only ref changes still need the old descriptor.
// Defer those and component refreshes in post-order: effects must see all
// host refs installed and run child-first in sibling order.
func (i *instance) updateHosts(host Host, refs, components *commitList) {
	if i == nil || i.flags == 0 {
		return
	}
	for _, child := range i.children {
		child.updateHosts(host, refs, components)
	}
	if i.flags&update != 0 {
		if i.kind == textKind {
			host.SetText(i.ref, i.node.(*textNode).content)
		} else {
			i.node.(hostElement).apply(i.ref, i.committed)
		}
	}
	switch {
	case i.flags&refChange != 0:
		refs.add(i)
	case i.component != nil:
		components.add(i)
	default:
		i.publish()
	}
}

func (i *instance) publish() {
	i.committed = i.node
	i.flags = 0
}

func (i *instance) attachRef() {
	setter := i.node.(hostElement).hostRef()
	if i.committed != nil {
		if prev, ok := i.committed.(hostElement).hostRef().(hostRefSetter); ok {
			if prev == setter {
				return
			}
			prev.clearHostRef(i.ref)
		}
	}
	if setter != nil {
		setter.SetHostRef(i.ref)
	}
}

func (i *instance) refresh() {
	c := i.component
	first := i.first()
	c.ref.mu.Lock()
	c.ref.host = first
	c.ref.mu.Unlock()

	for _, hook := range c.hooks {
		effect, ok := hook.(*effectHookState)
		if !ok {
			continue
		}
		effect.mu.Lock()
		pending := effect.pending
		effect.mu.Unlock()
		if pending {
			c.owner.queueEffect(effect)
		}
	}
}

func (i *instance) insert(before HostNode) {
	if before == nil {
		i.host.root.host.AppendChild(i.host.node, i.ref)
		return
	}
	i.host.root.host.InsertBefore(i.host.node, i.ref, before)
}

// appendChildren builds a detached host subtree in order. All descendants
// are fresh, so there are no existing siblings or external moves to check.
func (i *instance) appendChildren() {
	for _, child := range i.children {
		if child == nil {
			continue
		}
		if child.ref == nil {
			child.appendChildren()
		} else {
			child.insert(nil)
		}
	}
}

// placeChildren walks an existing branch backwards so each next sibling is
// already in position when it becomes the anchor for the preceding branch.
func (i *instance) placeChildren() {
	if i.ref != nil && i.committed == nil {
		i.appendChildren()
		return
	}

	var before HostNode
	if i.ref == nil {
		before = i.anchor()
	}
	for _, child := range slices.Backward(i.children) {
		before = child.place(before)
	}
}

// place moves a branch as a unit. A committed node outside its host parent
// was moved by the application; only newly created output may be attached.
func (i *instance) place(before HostNode) HostNode {
	if i == nil {
		return before
	}
	if i.ref != nil {
		h := i.host
		if !h.contains(i.ref) {
			if i.committed != nil {
				return before
			}
			i.insert(before)
		} else if !h.same(h.root.host.NextSiblingOf(i.ref), before) {
			i.insert(before)
		}
		return i.ref
	}
	for _, child := range slices.Backward(i.children) {
		before = child.place(before)
	}
	return before
}

func (i *instance) remove() {
	i.detach()
	i.dispose()
}

func (i *instance) detach() {
	if i.ref != nil {
		i.host.remove(i.ref)
		return
	}
	for _, child := range i.deletions {
		child.detach()
	}
	for _, child := range i.children {
		if child != nil {
			child.detach()
		}
	}
}

// dispose disconnects callbacks before pooling, so a stale setter or boundary
// reset cannot reach a new occupant. Parent-first traversal orders cleanups.
func (i *instance) dispose() {
	if i.component != nil {
		i.component.destroy()
	}
	if i.boundary != nil {
		i.boundary.invalidate()
	}
	for _, child := range i.deletions {
		child.dispose()
	}
	for _, child := range i.children {
		if child != nil {
			child.dispose()
		}
	}
	if el, ok := i.committed.(hostElement); ok && el.hostRef() != nil {
		r := i.host.root
		i.next = r.retiredRefs
		r.retiredRefs = i
		return
	}
	i.recycle()
}

func (r *Root) clearRefs() {
	for i := r.retiredRefs; i != nil; i = r.retiredRefs {
		r.retiredRefs = i.next
		if setter, ok := i.committed.(hostElement).hostRef().(hostRefSetter); ok {
			setter.clearHostRef(i.ref)
		}
		i.recycle()
	}
}

func (i *instance) recycle() {
	*i = instance{}
	instances.Put(i)
}

// runEffects separates cleanup from setup so siblings cannot observe a mix
// of old subscriptions and new ones within the same phase.
func runEffects(queue []*effectHookState) {
	for _, e := range queue {
		e.mu.Lock()
		cleanup := e.cleanup
		e.cleanup = nil
		e.mu.Unlock()
		if cleanup != nil {
			cleanup()
		}
	}
	for _, e := range queue {
		e.setup()
	}
}

func (e *effectHookState) setup() {
	e.mu.Lock()
	if !e.pending || e.destroyed {
		e.mu.Unlock()
		return
	}
	simpleFn, cleanupFn := e.simpleFn, e.cleanupFn
	e.pending = false
	e.mu.Unlock()
	if simpleFn != nil {
		simpleFn()
		return
	}
	if cleanupFn == nil {
		return
	}
	cleanup := cleanupFn()
	if cleanup == nil {
		return
	}
	e.mu.Lock()
	if e.destroyed {
		e.mu.Unlock()
		cleanup()
		return
	}
	e.cleanup = cleanup
	e.mu.Unlock()
}

func (r *Root) queueEffect(e *effectHookState) {
	r.effectsMu.Lock()
	defer r.effectsMu.Unlock()
	if e.isLayout {
		r.layoutEffects = append(r.layoutEffects, e)
	} else {
		r.effects = append(r.effects, e)
	}
}

// afterCommit finishes layout work in the commit task. Passive updates share
// one macrotask unless a follow-up render needs to drain them sooner.
func (r *Root) afterCommit() {
	r.effectsMu.Lock()
	queue := r.layoutEffects
	r.layoutEffects = nil
	r.effectsMu.Unlock()
	runEffects(queue)
	r.effectsMu.Lock()
	schedule := len(r.effects) > 0 && !r.effectsScheduled
	if schedule {
		r.effectsScheduled = true
	}
	r.effectsMu.Unlock()
	if schedule {
		if loop := r.host.Scheduler(); loop != nil {
			loop.QueueMacrotask(r.flushEffects)
		} else {
			r.host.Schedule(r.flushEffects)
		}
	}
}

func (r *Root) flushEffects() {
	r.effectsMu.Lock()
	queue := r.effects
	r.effects = nil
	r.effectsScheduled = false
	r.effectsMu.Unlock()
	runEffects(queue)
}
