package kitex

import (
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/terminal"
)

var (
	renderMutex sync.Mutex
	activeRoots = make(map[dom.Element]*Root)
)

// flushPassBudget bounds how many full dirty-list drains a single flush may
// perform, so a component that re-flags itself from a layout effect cannot
// hold the flush guard forever.
const flushPassBudget = 10

type dirtyWork interface {
	getRoot() *Root
}

func init() {
	OnComponentDirty = func(node Node) {
		comp, ok := node.(componentInstance)
		if !ok {
			return
		}

		root := comp.getRoot()
		if root != nil && root.container != nil {
			root.enqueue(comp)
		}
	}
}

func (r *Root) enqueue(work dirtyWork) {
	r.flushMu.Lock()
	if !slices.Contains(r.dirty, work) {
		r.dirty = append(r.dirty, work)
	}
	schedule := r.flushingDepth == 0 && !r.scheduled
	if schedule {
		r.scheduled = true
	}
	r.flushMu.Unlock()
	if schedule {
		r.host.Schedule(r.flush)
	}
}

func (r *Root) flush() {
	r.flushMu.Lock()
	r.scheduled = false
	if r.flushingDepth > 0 {
		r.flushMu.Unlock()
		return
	}
	r.flushingDepth++
	r.flushMu.Unlock()
	r.flushEffects()
	r.finishFlush()
}

func (r *Root) finishFlush() {
	released := false
	defer func() {
		if !released {
			r.flushMu.Lock()
			r.flushingDepth--
			r.flushMu.Unlock()
		}
	}()

	for range flushPassBudget {
		if !r.runDirtyBatch() {
			released = true
			return
		}

		// Layout effects can unmount the root, so they must run after
		// runDirtyBatch releases renderMutex.
		r.afterCommit()
	}

	// Yield after the final pass. If work remains, arrange another flush
	// unless an outer flush owns it or the DOM host has no scheduler.
	r.flushMu.Lock()
	r.flushingDepth--
	released = true
	schedule := len(r.dirty) > 0 && r.flushingDepth == 0 && !r.scheduled
	if h, ok := r.host.(domHost); ok && h.scheduler() == nil {
		schedule = false
	}
	if schedule {
		r.scheduled = true
	}
	r.flushMu.Unlock()
	if schedule {
		r.host.Schedule(r.flush)
	}
}

// runDirtyBatch processes one snapshot of the root's dirty queue.
func (r *Root) runDirtyBatch() bool {
	renderMutex.Lock()
	defer renderMutex.Unlock()

	r.flushMu.Lock()
	if len(r.dirty) == 0 {
		// Release the guard before unlocking. Otherwise a worker could enqueue
		// work, see an active flush, and leave that work unscheduled.
		r.flushingDepth--
		r.flushMu.Unlock()
		return false
	}
	currentDirty := r.dirty
	r.dirty = r.buffer[:0]
	r.buffer = currentDirty
	r.flushMu.Unlock()
	for _, work := range currentDirty {
		if f, ok := work.(*boundaryFailure); ok {
			f.flush()
			continue
		}
		comp := work.(componentInstance)
		if !comp.IsDirty() {
			continue
		}
		ref := comp.getRef()
		if ref == nil {
			continue
		}
		ref.mu.Lock()
		activeNode := ref.node
		ref.mu.Unlock()
		if activeNode != comp {
			continue
		}
		parentEl := comp.getDOMParent()
		if parentEl.node == nil {
			continue
		}
		if doc := parentEl.document(); doc != nil {
			if term := terminal.FromDocument(doc); term != nil && term.IsClosed() {
				comp.ClearDirty()
				continue
			}
		}
		oldRendered := comp.Rendered()
		err, stack := catchRender(func() {
			defer comp.restoreContexts()()
			comp.ClearDirty()
			refs := comp.realNodes()
			anchor := resolveDOMAnchor(comp, parentEl, refs)
			next := comp.ReRender()
			comp.setRefs(reconcile(parentEl, oldRendered, next, refs, anchor))
			updateAncestorRefs(comp)
		})
		if err != nil {
			if oldRendered != comp.Rendered() {
				discardBranch(oldRendered, parentEl)
			}
			handleDirtyPanic(comp, err, stack)
		}
	}
	clear(currentDirty)

	return true
}

// Render mounts or reconciles a Virtual DOM root node into the specified host container.
func Render(root Node, container dom.Element) {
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
		r = CreateRootIn(container)
		r.closeWithTerminal = true
		activeRoots[container] = r
	}
	renderMutex.Unlock()
	r.renderTree(root)
}

// Unmount destroys the Virtual DOM tree in container without removing the container.
func Unmount(container dom.Element) {
	Render(nil, container)
}

func (r *Root) clearTree() {
	renderMutex.Lock()
	defer renderMutex.Unlock()
	p := hostParent{r, r.container}
	if el := r.Container(); el != nil && activeRoots[el] == r {
		delete(activeRoots, el)
	}
	if r.tree != nil {
		reconcile(p, r.tree, nil, r.tree.(nodeInternal).realNodes(), nil)
		r.tree = nil
	}
}

func (r *Root) renderTree(next Node) {
	if r.container == nil || r.host == nil {
		return
	}
	if next == nil {
		r.clearTree()
		return
	}
	if !r.reconcileTree(next) {
		return
	}
	finished := false
	defer func() {
		if !finished {
			r.flushMu.Lock()
			r.flushingDepth--
			r.flushMu.Unlock()
		}
	}()
	r.afterCommit()
	finished = true
	r.finishFlush()
}

func (r *Root) reconcileTree(next Node) bool {
	renderMutex.Lock()
	defer renderMutex.Unlock()
	if r.unmounted.Load() {
		return false
	}
	p := hostParent{r, r.container}
	if doc := p.document(); doc != nil {
		if term := terminal.FromDocument(doc); term != nil {
			if term.IsClosed() {
				return false
			}
			bindTerminalScheduler(term)
			if r.closeWithTerminal {
				r.closeWithTerminal = false
				term.OnClose(r.Unmount)
			}
		}
	}
	r.flushMu.Lock()
	r.flushingDepth++
	r.flushMu.Unlock()
	committed := false
	defer func() {
		if !committed {
			r.flushMu.Lock()
			r.flushingDepth--
			r.flushMu.Unlock()
		}
	}()
	old := r.tree
	r.tree = next
	if el := r.Container(); el != nil {
		activeRoots[el] = r
	}
	setDOMParent(next, p)
	if old != nil {
		reconcile(p, old, next, old.(nodeInternal).realNodes(), nil)
	} else {
		for _, n := range p.mount(next) {
			if n != nil {
				r.host.AppendChild(r.container, n)
			}
		}
	}
	committed = true
	return true
}

func reconcile(parent hostParent, oldNode, newNode Node, realNodes []HostNode, anchor HostNode) []HostNode {
	if oldNode == nil && newNode == nil {
		return nil
	}

	setDOMParent(newNode, parent)

	if oldNode == newNode {
		if comp, ok := oldNode.(componentInstance); !ok || !comp.IsDirty() {
			return realNodes
		}
	}

	// 1. Mount
	if oldNode == nil && newNode != nil {
		newReals := parent.mount(newNode)
		for _, newReal := range newReals {
			safeInsertBefore(parent, newReal, anchor)
		}
		return newReals
	}

	// 2. Unmount
	if oldNode != nil && newNode == nil {
		destroyNode(oldNode)
		for _, realNode := range realNodes {
			if realNode != nil {
				if parent.contains(realNode) {
					parent.remove(realNode)
				}
				clearHostSubscriptions(realNode)
			}
		}
		return nil
	}

	// 3. Replace on tag or key mismatch
	if oldNode.TagName() != newNode.TagName() || oldNode.Key() != newNode.Key() {
		if EnableDevMode && oldNode.TagName() != newNode.TagName() && oldNode.Key() == "" && newNode.Key() == "" {
			kitelog.Warn("Keyless type mismatch replacement detected. This can cause visual ordering swap or cell position leaks in dynamic lists. Consider adding unique keys.",
				"parent", parent.node,
				"oldTag", oldNode.TagName(),
				"newTag", newNode.TagName(),
			)
		}
		destroyNode(oldNode)
		if len(realNodes) > 0 {
			nextSibling := parent.root.host.NextSiblingOf(realNodes[len(realNodes)-1])
			for _, oldReal := range realNodes {
				if oldReal != nil {
					if parent.contains(oldReal) {
						parent.remove(oldReal)
					}
					clearHostSubscriptions(oldReal)
				}
			}
			newReals := parent.mount(newNode)
			for _, newReal := range newReals {
				safeInsertBefore(parent, newReal, nextSibling)
			}
			return newReals
		} else {
			newReals := parent.mount(newNode)
			for _, newReal := range newReals {
				safeInsertBefore(parent, newReal, anchor)
			}
			return newReals
		}
	}

	// 4. Update in place
	if b, ok := newNode.(*ErrorBoundaryNode); ok {
		b.update(oldNode.(*ErrorBoundaryNode), anchor)
		return b.refs
	}
	// Provider Node:
	if oldProv, ok := oldNode.(providerInstance); ok {
		newProv := newNode.(providerInstance)

		newProv.updateFrom(oldProv)
		newProv.pushEntry()
		defer newProv.popEntry()
		for _, child := range newProv.Children() {
			bindChild(child, parent, newProv)
		}

		reconcileChildren(parent, oldProv, newProv, oldProv.Children(), newProv.Children(), anchor)

		reals := collectChildrenRealNodes(newProv.Children())
		newProv.setRefs(reals)
		return reals
	}

	// Fragment Node:
	if oldNode.TagName() == "#fragment" {
		for _, child := range newNode.Children() {
			bindChild(child, parent, newNode)
		}
		reconcileChildren(parent, oldNode, newNode, oldNode.Children(), newNode.Children(), anchor)
		reals := collectChildrenRealNodes(newNode.Children())
		newNode.(nodeInternal).setRefs(reals)
		return reals
	}

	// Component Node:
	if oldComp, ok := oldNode.(componentInstance); ok {
		newComp := newNode.(componentInstance)

		oldRendered := oldComp.Rendered()
		newComp.ClearDirty()
		newNode.(nodeInternal).updateHost(realNodes, oldNode)
		newComp.setDOMAnchor(anchor)

		newReals := reconcile(parent, oldRendered, newComp.Rendered(), realNodes, anchor)
		newComp.setRefs(newReals)
		return newReals
	}

	// Text Node:
	if oldNode.TagName() == "#text" {
		newNode.(nodeInternal).updateHost(realNodes, oldNode)
		return realNodes
	}

	// Element Node:
	newNode.(nodeInternal).updateHost(realNodes, oldNode)
	if len(realNodes) > 0 && realNodes[0] != nil {
		el := hostParent{parent.root, realNodes[0]}
		for _, child := range newNode.Children() {
			bindChild(child, el, newNode)
		}
		reconcileChildren(el, oldNode, newNode, oldNode.Children(), newNode.Children(), nil)
	}
	return realNodes
}

type providerInstance interface {
	nodeInternal
	pushEntry()
	popEntry()
	initEntry()
	updateFrom(old providerInstance)
}

type flatNode struct {
	node      Node
	providers []providerInstance
}

func countFlatNodes(nodes []Node) int {
	count := 0
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if prov, ok := n.(providerInstance); ok {
			count += countFlatNodes(prov.Children())
		} else if n.TagName() == "#fragment" {
			count += countFlatNodes(n.Children())
		} else {
			count++
		}
	}
	return count
}

func flattenNodes(nodes []Node, activeProviders []providerInstance, out []flatNode) []flatNode {
	return flattenNodesRec(nodes, activeProviders, out)
}

func flattenNodesRec(nodes []Node, activeProviders []providerInstance, out []flatNode) []flatNode {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if prov, ok := n.(providerInstance); ok {
			out = flattenNodesRec(prov.Children(), append(activeProviders, prov), out)
		} else if n.TagName() == "#fragment" {
			out = flattenNodesRec(n.Children(), activeProviders, out)
		} else {
			out = append(out, flatNode{node: n, providers: activeProviders})
		}
	}
	return out
}

func reconcileFlat(parent hostParent, oldFlat, newFlat flatNode, realNodes []HostNode, anchor HostNode) []HostNode {
	for i := 0; i < len(newFlat.providers); i++ {
		newProv := newFlat.providers[i]
		setDOMParent(newProv, parent)
		if i < len(oldFlat.providers) {
			oldProv := oldFlat.providers[i]
			newProv.updateFrom(oldProv)
		}
	}

	for _, prov := range newFlat.providers {
		prov.pushEntry()
		defer prov.popEntry()
	}
	return reconcile(parent, oldFlat.node, newFlat.node, realNodes, anchor)
}

func instantiateFlat(parent hostParent, newFlat flatNode) []HostNode {
	for _, prov := range newFlat.providers {
		setDOMParent(prov, parent)
		prov.initEntry()
		prov.pushEntry()
	}
	defer func() {
		for _, v := range slices.Backward(newFlat.providers) {
			v.popEntry()
		}
	}()
	setDOMParent(newFlat.node, parent)
	return parent.mount(newFlat.node)
}

var keyMapPool = sync.Pool{
	New: func() any {
		return make(map[string]int)
	},
}

var keylessMapPool = sync.Pool{
	New: func() any {
		return make(map[string][]int)
	},
}

var keylessIterPool = sync.Pool{
	New: func() any {
		return make(map[string]int)
	},
}

var nodeSlicePool = sync.Pool{
	New: func() any {
		s := make([]Node, 128)
		return &s
	},
}

var flatNodeSlicePool = sync.Pool{
	New: func() any {
		s := make([]flatNode, 0, 128)
		return &s
	},
}

var nodeSliceMapPool = sync.Pool{
	New: func() any {
		return make(map[Node][]HostNode, 32)
	},
}

func reconcileChildren(parent hostParent, oldParent, newParent Node, oldChildren, newChildren []Node, anchor HostNode) {
	hasP := false
	if op, ok := oldParent.(nodeInternal); ok && op.hasDirectProvider() {
		hasP = true
	} else if np, ok := newParent.(nodeInternal); ok && np.hasDirectProvider() {
		hasP = true
	}

	if hasP {
		reconcileChildrenFlat(parent, oldChildren, newChildren, anchor)
		return
	}

	if len(oldChildren) == 0 {
		for i := range newChildren {
			if newChildren[i] != nil {
				setDOMParent(newChildren[i], parent)
				newReals := parent.mount(newChildren[i])
				for _, newReal := range newReals {
					safeInsertBefore(parent, newReal, anchor)
				}
			}
		}
		return
	}

	if len(newChildren) == 0 {
		for i := range oldChildren {
			if oldChildren[i] != nil {
				realNodes := oldChildren[i].(nodeInternal).realNodes()
				destroyNode(oldChildren[i])
				for _, realNode := range realNodes {
					if realNode != nil {
						if parent.contains(realNode) {
							parent.remove(realNode)
						}
						clearHostSubscriptions(realNode)
					}
				}
			}
		}
		return
	}

	if len(oldChildren) == 1 && len(newChildren) == 1 {
		oldChild := oldChildren[0]
		newChild := newChildren[0]
		if sameNode(oldChild, newChild) {
			var realNodes []HostNode
			if oldChild != nil {
				realNodes = oldChild.(nodeInternal).realNodes()
			}
			reconcile(parent, oldChild, newChild, realNodes, anchor)
			return
		}
	}

	n := len(oldChildren)
	var oldS []Node
	var pooledOldS *[]Node
	if n <= 128 {
		pooledOldS = nodeSlicePool.Get().(*[]Node)
		oldS = (*pooledOldS)[:n]
	} else {
		oldS = make([]Node, n)
	}
	copy(oldS, oldChildren)

	oldStartIdx := 0
	newStartIdx := 0
	oldEndIdx := n - 1
	newEndIdx := len(newChildren) - 1

	var oldKeyMap map[string]int
	var oldKeylessMap map[string][]int
	var oldKeylessIter map[string]int
	defer func() {
		if oldKeyMap != nil {
			clear(oldKeyMap)
			keyMapPool.Put(oldKeyMap)
		}
		if oldKeylessMap != nil {
			for k := range oldKeylessMap {
				oldKeylessMap[k] = oldKeylessMap[k][:0]
				delete(oldKeylessMap, k)
			}
			keylessMapPool.Put(oldKeylessMap)
		}
		if oldKeylessIter != nil {
			clear(oldKeylessIter)
			keylessIterPool.Put(oldKeylessIter)
		}
	}()

	insertBeforeRef := anchor
	var nodeMap map[Node][]HostNode

	for oldStartIdx <= oldEndIdx && newStartIdx <= newEndIdx {
		for oldStartIdx <= oldEndIdx && oldS[oldStartIdx] == nil {
			oldStartIdx++
		}
		for oldEndIdx >= oldStartIdx && oldS[oldEndIdx] == nil {
			oldEndIdx--
		}
		for newStartIdx <= newEndIdx && newChildren[newStartIdx] == nil {
			newStartIdx++
		}
		for newEndIdx >= newStartIdx && newChildren[newEndIdx] == nil {
			newEndIdx--
		}
		if oldStartIdx > oldEndIdx || newStartIdx > newEndIdx {
			break
		}

		oldStartNode := oldS[oldStartIdx]
		newStartNode := newChildren[newStartIdx]
		oldEndNode := oldS[oldEndIdx]
		newEndNode := newChildren[newEndIdx]

		// Case 1: Old Start == New Start (no move needed)
		if sameNode(oldStartNode, newStartNode) {
			var realNodes []HostNode
			if nodeMap != nil {
				realNodes = nodeMap[oldStartNode]
			} else {
				realNodes = oldChildren[oldStartIdx].(nodeInternal).realNodes()
			}
			refNode := findNextDOMAnchor(oldS, oldStartIdx+1, oldEndIdx, nodeMap, oldChildren, insertBeforeRef)
			reconcile(parent, oldStartNode, newStartNode, realNodes, refNode)
			oldS[oldStartIdx] = nil
			oldStartIdx++
			newStartIdx++
			continue
		}

		// Case 2: Old End == New End (no move needed)
		if sameNode(oldEndNode, newEndNode) {
			var realNodes []HostNode
			if nodeMap != nil {
				realNodes = nodeMap[oldEndNode]
			} else {
				realNodes = oldChildren[oldEndIdx].(nodeInternal).realNodes()
			}
			refNode := findNextDOMAnchor(oldS, oldEndIdx+1, n-1, nodeMap, oldChildren, insertBeforeRef)
			newReals := reconcile(parent, oldEndNode, newEndNode, realNodes, refNode)
			if len(newReals) > 0 {
				insertBeforeRef = newReals[0]
			}
			oldS[oldEndIdx] = nil
			oldEndIdx--
			newEndIdx--
			continue
		}

		// Case 3-5: Move needed. Ensure map is populated.
		if nodeMap == nil {
			nodeMap = nodeSliceMapPool.Get().(map[Node][]HostNode)
			for i := oldStartIdx; i <= oldEndIdx; i++ {
				if oldS[i] != nil {
					nodeMap[oldS[i]] = oldS[i].(nodeInternal).realNodes()
				}
			}
		}

		// Case 3: Old Start goes to New End -> move it after current oldEnd
		if sameNode(oldStartNode, newEndNode) {
			domNodes := nodeMap[oldStartNode]
			var afterEndRef HostNode
			endNodes := nodeMap[oldEndNode]
			if len(endNodes) > 0 {
				afterEndRef = parent.root.host.NextSiblingOf(endNodes[len(endNodes)-1])
			} else {
				afterEndRef = findNextDOMAnchor(oldS, oldEndIdx+1, n-1, nodeMap, oldChildren, insertBeforeRef)
			}
			newReals := reconcile(parent, oldStartNode, newEndNode, domNodes, afterEndRef)
			for _, node := range newReals {
				safeInsertBefore(parent, node, afterEndRef)
			}
			if len(newReals) > 0 {
				insertBeforeRef = newReals[0]
			}
			oldS[oldStartIdx] = nil
			oldStartIdx++
			newEndIdx--
			continue
		}

		// Case 4: Old End goes to New Start -> move it before current oldStart
		if sameNode(oldEndNode, newStartNode) {
			domNodes := nodeMap[oldEndNode]
			var refNode HostNode
			for i := oldStartIdx; i < oldEndIdx; i++ {
				if oldS[i] != nil {
					var oldReals []HostNode
					if nodeMap != nil {
						oldReals = nodeMap[oldS[i]]
					} else {
						oldReals = oldChildren[i].(nodeInternal).realNodes()
					}
					if len(oldReals) > 0 {
						refNode = oldReals[0]
						break
					}
				}
			}
			if refNode == nil {
				refNode = insertBeforeRef
			}
			newReals := reconcile(parent, oldEndNode, newStartNode, domNodes, refNode)
			for _, node := range newReals {
				safeInsertBefore(parent, node, refNode)
			}
			oldS[oldEndIdx] = nil
			oldEndIdx--
			newStartIdx++
			continue
		}

		// Case 5: Complex lookup by key
		if oldKeyMap == nil {
			oldKeyMap = keyMapPool.Get().(map[string]int)
			for idx := oldStartIdx; idx <= oldEndIdx; idx++ {
				if oldS[idx] != nil {
					if key := oldS[idx].Key(); key != "" {
						oldKeyMap[key] = idx
					}
				}
			}
		}

		newKey := newStartNode.Key()
		matchedIdx := -1
		if newKey != "" {
			if idx, found := oldKeyMap[newKey]; found && oldS[idx] != nil {
				matchedIdx = idx
			}
		} else {
			if oldKeylessMap == nil {
				oldKeylessMap = keylessMapPool.Get().(map[string][]int)
				oldKeylessIter = keylessIterPool.Get().(map[string]int)
				for idx := oldStartIdx; idx <= oldEndIdx; idx++ {
					if oldS[idx] != nil && oldS[idx].Key() == "" {
						tag := oldS[idx].TagName()
						oldKeylessMap[tag] = append(oldKeylessMap[tag], idx)
					}
				}
			}
			tag := newStartNode.TagName()
			indices := oldKeylessMap[tag]
			iter := oldKeylessIter[tag]
			for iter < len(indices) {
				idx := indices[iter]
				oldKeylessIter[tag] = iter + 1
				if idx >= oldStartIdx && idx <= oldEndIdx && oldS[idx] != nil {
					matchedIdx = idx
					break
				}
				iter++
			}
		}

		if matchedIdx != -1 {
			if EnableDevMode && newKey == "" {
				kitelog.Warn("Keyless node shifting detected during reconciliation. This can cause layout corruption and visual ordering issues. Consider adding a unique 'Key' property.",
					"parent", parent.node,
					"child", newStartNode.TagName(),
				)
			}
			matchedNode := oldS[matchedIdx]
			matchedReal := nodeMap[matchedNode]
			var refNode HostNode
			for i := oldStartIdx; i <= oldEndIdx; i++ {
				if i == matchedIdx {
					continue
				}
				if oldS[i] != nil {
					var oldReals []HostNode
					if nodeMap != nil {
						oldReals = nodeMap[oldS[i]]
					} else {
						oldReals = oldChildren[i].(nodeInternal).realNodes()
					}
					if len(oldReals) > 0 {
						refNode = oldReals[0]
						break
					}
				}
			}
			if refNode == nil {
				refNode = insertBeforeRef
			}
			newReals := reconcile(parent, matchedNode, newStartNode, matchedReal, refNode)
			for _, node := range newReals {
				safeInsertBefore(parent, node, refNode)
			}
			if key := matchedNode.Key(); key != "" && oldKeyMap != nil {
				delete(oldKeyMap, key)
			}
			oldS[matchedIdx] = nil
		} else {
			setDOMParent(newStartNode, parent)
			newReals := parent.mount(newStartNode)
			var refNode HostNode
			// We cannot just blindly use `insertBeforeRef` here. If the previous `oldStartNode`
			// was an `emptyNode` (which generates no real DOM nodes), it would fail to provide
			// a valid DOM anchor and default to `nil`, incorrectly appending the new nodes at the end.
			// Instead, we scan forward through the remaining old nodes to find the first one
			// that has actual real DOM nodes attached to it, and use that as our anchor.
			for i := oldStartIdx; i <= oldEndIdx; i++ {
				if oldS[i] != nil {
					var oldReals []HostNode
					if nodeMap != nil {
						oldReals = nodeMap[oldS[i]]
					} else {
						oldReals = oldChildren[i].(nodeInternal).realNodes()
					}
					if len(oldReals) > 0 {
						refNode = oldReals[0]
						break
					}
				}
			}
			if refNode == nil {
				refNode = insertBeforeRef
			}
			for _, node := range newReals {
				safeInsertBefore(parent, node, refNode)
			}
		}
		newStartIdx++
	}

	// Insert remaining new nodes at the end
	if newStartIdx <= newEndIdx {
		var refNode HostNode
		for i := oldStartIdx; i <= oldEndIdx; i++ {
			if oldS[i] != nil {
				var oldReals []HostNode
				if nodeMap != nil {
					oldReals = nodeMap[oldS[i]]
				} else {
					oldReals = oldChildren[i].(nodeInternal).realNodes()
				}
				if len(oldReals) > 0 {
					refNode = oldReals[0]
					break
				}
			}
		}
		if refNode == nil {
			refNode = insertBeforeRef
		}
		for newStartIdx <= newEndIdx {
			if newChildren[newStartIdx] != nil {
				setDOMParent(newChildren[newStartIdx], parent)
				newReals := parent.mount(newChildren[newStartIdx])
				for _, newReal := range newReals {
					safeInsertBefore(parent, newReal, refNode)
				}
			}
			newStartIdx++
		}
	}

	// Remove remaining unmatched old nodes
	for i := oldStartIdx; i <= oldEndIdx; i++ {
		if oldS[i] != nil {
			var oldReals []HostNode
			if nodeMap != nil {
				oldReals = nodeMap[oldS[i]]
			} else {
				oldReals = oldChildren[i].(nodeInternal).realNodes()
			}
			destroyNode(oldS[i])
			for _, oldReal := range oldReals {
				if oldReal != nil {
					if parent.contains(oldReal) {
						parent.remove(oldReal)
					}
					clearHostSubscriptions(oldReal)
				}
			}
		}
	}

	if pooledOldS != nil {
		for i := range *pooledOldS {
			(*pooledOldS)[i] = nil
		}
		nodeSlicePool.Put(pooledOldS)
	}

	if nodeMap != nil {
		clear(nodeMap)
		nodeSliceMapPool.Put(nodeMap)
	}
}

func reconcileChildrenFlat(parent hostParent, oldChildren, newChildren []Node, anchor HostNode) {
	capacityOld := countFlatNodes(oldChildren)
	capacityNew := countFlatNodes(newChildren)

	var flatOldPtr, flatNewPtr, oldSPtr *[]flatNode
	var flatOld, flatNew, oldS []flatNode

	if capacityOld <= 128 {
		flatOldPtr = flatNodeSlicePool.Get().(*[]flatNode)
		flatOld = flattenNodes(oldChildren, nil, (*flatOldPtr)[:0])
	} else {
		flatOld = flattenNodes(oldChildren, nil, make([]flatNode, 0, capacityOld))
	}

	if capacityNew <= 128 {
		flatNewPtr = flatNodeSlicePool.Get().(*[]flatNode)
		flatNew = flattenNodes(newChildren, nil, (*flatNewPtr)[:0])
	} else {
		flatNew = flattenNodes(newChildren, nil, make([]flatNode, 0, capacityNew))
	}

	defer func() {
		if flatOldPtr != nil {
			for i := range *flatOldPtr {
				(*flatOldPtr)[i] = flatNode{}
			}
			*flatOldPtr = (*flatOldPtr)[:0]
			flatNodeSlicePool.Put(flatOldPtr)
		}
		if flatNewPtr != nil {
			for i := range *flatNewPtr {
				(*flatNewPtr)[i] = flatNode{}
			}
			*flatNewPtr = (*flatNewPtr)[:0]
			flatNodeSlicePool.Put(flatNewPtr)
		}
		if oldSPtr != nil {
			for i := range *oldSPtr {
				(*oldSPtr)[i] = flatNode{}
			}
			flatNodeSlicePool.Put(oldSPtr)
		}
	}()

	if len(flatOld) == 0 {
		for i := range flatNew {
			newReals := instantiateFlat(parent, flatNew[i])
			for _, newReal := range newReals {
				safeInsertBefore(parent, newReal, anchor)
			}
		}
		return
	}

	if len(flatNew) == 0 {
		for i := range flatOld {
			realNodes := flatOld[i].node.(nodeInternal).realNodes()
			destroyNode(flatOld[i].node)
			for _, realNode := range realNodes {
				if realNode != nil {
					if parent.contains(realNode) {
						parent.remove(realNode)
					}
					clearHostSubscriptions(realNode)
				}
			}
		}
		return
	}

	if len(flatOld) == 1 && len(flatNew) == 1 {
		oldChild := flatOld[0]
		newChild := flatNew[0]
		if sameNode(oldChild.node, newChild.node) {
			var realNodes = oldChild.node.(nodeInternal).realNodes()
			reconcileFlat(parent, oldChild, newChild, realNodes, anchor)
			return
		}
	}

	n := len(flatOld)
	if n <= 128 {
		oldSPtr = flatNodeSlicePool.Get().(*[]flatNode)
		oldS = (*oldSPtr)[:n]
	} else {
		oldS = make([]flatNode, n)
	}
	copy(oldS, flatOld)

	oldStartIdx := 0
	newStartIdx := 0
	oldEndIdx := n - 1
	newEndIdx := len(flatNew) - 1

	var oldKeyMap map[string]int
	var oldKeylessMap map[string][]int
	var oldKeylessIter map[string]int
	defer func() {
		if oldKeyMap != nil {
			clear(oldKeyMap)
			keyMapPool.Put(oldKeyMap)
		}
		if oldKeylessMap != nil {
			for k := range oldKeylessMap {
				oldKeylessMap[k] = oldKeylessMap[k][:0]
				delete(oldKeylessMap, k)
			}
			keylessMapPool.Put(oldKeylessMap)
		}
		if oldKeylessIter != nil {
			clear(oldKeylessIter)
			keylessIterPool.Put(oldKeylessIter)
		}
	}()

	insertBeforeRef := anchor
	var nodeMap map[Node][]HostNode

	for oldStartIdx <= oldEndIdx && newStartIdx <= newEndIdx {
		for oldStartIdx <= oldEndIdx && oldS[oldStartIdx].node == nil {
			oldStartIdx++
		}
		for oldEndIdx >= oldStartIdx && oldS[oldEndIdx].node == nil {
			oldEndIdx--
		}
		if oldStartIdx > oldEndIdx || newStartIdx > newEndIdx {
			break
		}

		oldStartNode := oldS[oldStartIdx]
		newStartNode := flatNew[newStartIdx]
		oldEndNode := oldS[oldEndIdx]
		newEndNode := flatNew[newEndIdx]

		// Case 1: Old Start == New Start (no move needed)
		if sameNode(oldStartNode.node, newStartNode.node) {
			var realNodes []HostNode
			if nodeMap != nil {
				realNodes = nodeMap[oldStartNode.node]
			} else {
				realNodes = flatOld[oldStartIdx].node.(nodeInternal).realNodes()
			}
			refNode := findNextDOMAnchorFlat(oldS, oldStartIdx+1, oldEndIdx, nodeMap, flatOld, insertBeforeRef)
			reconcileFlat(parent, oldStartNode, newStartNode, realNodes, refNode)
			oldS[oldStartIdx] = flatNode{}
			oldStartIdx++
			newStartIdx++
			continue
		}

		// Case 2: Old End == New End (no move needed)
		if sameNode(oldEndNode.node, newEndNode.node) {
			var realNodes []HostNode
			if nodeMap != nil {
				realNodes = nodeMap[oldEndNode.node]
			} else {
				realNodes = flatOld[oldEndIdx].node.(nodeInternal).realNodes()
			}
			refNode := findNextDOMAnchorFlat(oldS, oldEndIdx+1, n-1, nodeMap, flatOld, insertBeforeRef)
			newReals := reconcileFlat(parent, oldEndNode, newEndNode, realNodes, refNode)
			if len(newReals) > 0 {
				insertBeforeRef = newReals[0]
			}
			oldS[oldEndIdx] = flatNode{}
			oldEndIdx--
			newEndIdx--
			continue
		}

		// Case 3-5: Move needed. Ensure map is populated.
		if nodeMap == nil {
			nodeMap = nodeSliceMapPool.Get().(map[Node][]HostNode)
			for i := oldStartIdx; i <= oldEndIdx; i++ {
				if oldS[i].node != nil {
					nodeMap[oldS[i].node] = oldS[i].node.(nodeInternal).realNodes()
				}
			}
		}

		// Case 3: Old Start goes to New End -> move it after current oldEnd
		if sameNode(oldStartNode.node, newEndNode.node) {
			domNodes := nodeMap[oldStartNode.node]
			var afterEndRef HostNode
			endNodes := nodeMap[oldEndNode.node]
			if len(endNodes) > 0 {
				afterEndRef = parent.root.host.NextSiblingOf(endNodes[len(endNodes)-1])
			} else {
				afterEndRef = findNextDOMAnchorFlat(oldS, oldEndIdx+1, n-1, nodeMap, flatOld, insertBeforeRef)
			}
			newReals := reconcileFlat(parent, oldStartNode, newEndNode, domNodes, afterEndRef)
			for _, node := range newReals {
				safeInsertBefore(parent, node, afterEndRef)
			}
			if len(newReals) > 0 {
				insertBeforeRef = newReals[0]
			}
			oldS[oldStartIdx] = flatNode{}
			oldStartIdx++
			newEndIdx--
			continue
		}

		// Case 4: Old End goes to New Start -> move it before current oldStart
		if sameNode(oldEndNode.node, newStartNode.node) {
			domNodes := nodeMap[oldEndNode.node]
			var refNode HostNode
			for i := oldStartIdx; i < oldEndIdx; i++ {
				if oldS[i].node != nil {
					var oldReals []HostNode
					if nodeMap != nil {
						oldReals = nodeMap[oldS[i].node]
					} else {
						oldReals = flatOld[i].node.(nodeInternal).realNodes()
					}
					if len(oldReals) > 0 {
						refNode = oldReals[0]
						break
					}
				}
			}
			if refNode == nil {
				refNode = insertBeforeRef
			}
			newReals := reconcileFlat(parent, oldEndNode, newStartNode, domNodes, refNode)
			for _, node := range newReals {
				safeInsertBefore(parent, node, refNode)
			}
			oldS[oldEndIdx] = flatNode{}
			oldEndIdx--
			newStartIdx++
			continue
		}

		// Case 5: Complex lookup by key
		if oldKeyMap == nil {
			oldKeyMap = keyMapPool.Get().(map[string]int)
			for idx := oldStartIdx; idx <= oldEndIdx; idx++ {
				if oldS[idx].node != nil {
					if key := oldS[idx].node.Key(); key != "" {
						oldKeyMap[key] = idx
					}
				}
			}
		}

		newKey := newStartNode.node.Key()
		matchedIdx := -1
		if newKey != "" {
			if idx, found := oldKeyMap[newKey]; found && oldS[idx].node != nil {
				matchedIdx = idx
			}
		} else {
			if oldKeylessMap == nil {
				oldKeylessMap = keylessMapPool.Get().(map[string][]int)
				oldKeylessIter = keylessIterPool.Get().(map[string]int)
				for idx := oldStartIdx; idx <= oldEndIdx; idx++ {
					if oldS[idx].node != nil && oldS[idx].node.Key() == "" {
						tag := oldS[idx].node.TagName()
						oldKeylessMap[tag] = append(oldKeylessMap[tag], idx)
					}
				}
			}
			tag := newStartNode.node.TagName()
			indices := oldKeylessMap[tag]
			iter := oldKeylessIter[tag]
			for iter < len(indices) {
				idx := indices[iter]
				oldKeylessIter[tag] = iter + 1
				if idx >= oldStartIdx && idx <= oldEndIdx && oldS[idx].node != nil {
					matchedIdx = idx
					break
				}
				iter++
			}
		}

		if matchedIdx != -1 {
			if EnableDevMode && newKey == "" {
				kitelog.Warn("Keyless node shifting detected during flat reconciliation. This can cause layout corruption and visual ordering issues. Consider adding a unique 'Key' property.",
					"parent", parent.node,
					"child", newStartNode.node.TagName(),
				)
			}
			matchedNode := oldS[matchedIdx]
			matchedReal := nodeMap[matchedNode.node]
			var refNode HostNode
			for i := oldStartIdx; i <= oldEndIdx; i++ {
				if i == matchedIdx {
					continue
				}
				if oldS[i].node != nil {
					var oldReals []HostNode
					if nodeMap != nil {
						oldReals = nodeMap[oldS[i].node]
					} else {
						oldReals = flatOld[i].node.(nodeInternal).realNodes()
					}
					if len(oldReals) > 0 {
						refNode = oldReals[0]
						break
					}
				}
			}
			if refNode == nil {
				refNode = insertBeforeRef
			}
			newReals := reconcileFlat(parent, matchedNode, newStartNode, matchedReal, refNode)
			for _, node := range newReals {
				safeInsertBefore(parent, node, refNode)
			}
			if key := matchedNode.node.Key(); key != "" && oldKeyMap != nil {
				delete(oldKeyMap, key)
			}
			oldS[matchedIdx] = flatNode{}
		} else {
			newReals := instantiateFlat(parent, newStartNode)
			var refNode HostNode
			// We cannot just blindly use `insertBeforeRef` here. If the previous `oldStartNode`
			// was an `emptyNode` (which generates no real DOM nodes), it would fail to provide
			// a valid DOM anchor and default to `nil`, incorrectly appending the new nodes at the end.
			// Instead, we scan forward through the remaining old nodes to find the first one
			// that has actual real DOM nodes attached to it, and use that as our anchor.
			for i := oldStartIdx; i <= oldEndIdx; i++ {
				if oldS[i].node != nil {
					var oldReals []HostNode
					if nodeMap != nil {
						oldReals = nodeMap[oldS[i].node]
					} else {
						oldReals = flatOld[i].node.(nodeInternal).realNodes()
					}
					if len(oldReals) > 0 {
						refNode = oldReals[0]
						break
					}
				}
			}
			if refNode == nil {
				refNode = insertBeforeRef
			}
			for _, node := range newReals {
				safeInsertBefore(parent, node, refNode)
			}
		}
		newStartIdx++
	}

	// Insert remaining new nodes at the end
	if newStartIdx <= newEndIdx {
		var refNode HostNode
		for i := oldStartIdx; i <= oldEndIdx; i++ {
			if oldS[i].node != nil {
				var oldReals []HostNode
				if nodeMap != nil {
					oldReals = nodeMap[oldS[i].node]
				} else {
					oldReals = flatOld[i].node.(nodeInternal).realNodes()
				}
				if len(oldReals) > 0 {
					refNode = oldReals[0]
					break
				}
			}
		}
		if refNode == nil {
			refNode = insertBeforeRef
		}
		for newStartIdx <= newEndIdx {
			newReals := instantiateFlat(parent, flatNew[newStartIdx])
			for _, node := range newReals {
				safeInsertBefore(parent, node, refNode)
			}
			newStartIdx++
		}
	}

	// Remove remaining unmatched old nodes
	for i := oldStartIdx; i <= oldEndIdx; i++ {
		if oldS[i].node != nil {
			var oldReals []HostNode
			if nodeMap != nil {
				oldReals = nodeMap[oldS[i].node]
			} else {
				oldReals = flatOld[i].node.(nodeInternal).realNodes()
			}
			destroyNode(oldS[i].node)
			for _, oldReal := range oldReals {
				if oldReal != nil {
					if parent.contains(oldReal) {
						parent.remove(oldReal)
					}
					clearHostSubscriptions(oldReal)
				}
			}
		}
	}

	if nodeMap != nil {
		clear(nodeMap)
		nodeSliceMapPool.Put(nodeMap)
	}
}

func sameNode(n1, n2 Node) bool {
	if n1 == nil || n2 == nil {
		return false
	}
	return n1.TagName() == n2.TagName() && n1.Key() == n2.Key()
}

type componentDOMParentSetter interface {
	setDOMParent(hostParent)
}

func setDOMParent(n Node, parent hostParent) {
	if n == nil {
		return
	}
	if setter, ok := n.(componentDOMParentSetter); ok {
		setter.setDOMParent(parent)
	}
}

func safeInsertBefore(parent hostParent, newReal, refNode HostNode) {
	if newReal == nil {
		return
	}
	if refNode != nil && !parent.contains(refNode) {
		refNode = nil
	}
	parent.root.host.InsertBefore(parent.node, newReal, refNode)
}

func findNextDOMAnchor(oldS []Node, startIdx, endIdx int, nodeMap map[Node][]HostNode, oldChildren []Node, insertBeforeRef HostNode) HostNode {
	for i := startIdx; i <= endIdx; i++ {
		if i >= 0 && i < len(oldS) && oldS[i] != nil {
			var oldReals []HostNode
			if nodeMap != nil {
				oldReals = nodeMap[oldS[i]]
			} else {
				oldReals = oldChildren[i].(nodeInternal).realNodes()
			}
			if len(oldReals) > 0 {
				return oldReals[0]
			}
		}
	}
	return insertBeforeRef
}

func findNextDOMAnchorFlat(oldS []flatNode, startIdx, endIdx int, nodeMap map[Node][]HostNode, flatOld []flatNode, insertBeforeRef HostNode) HostNode {
	for i := startIdx; i <= endIdx; i++ {
		if i >= 0 && i < len(oldS) && oldS[i].node != nil {
			var oldReals []HostNode
			if nodeMap != nil {
				oldReals = nodeMap[oldS[i].node]
			} else {
				oldReals = flatOld[i].node.(nodeInternal).realNodes()
			}
			if len(oldReals) > 0 {
				return oldReals[0]
			}
		}
	}
	return insertBeforeRef
}

func bindChild(child Node, domParent hostParent, vdomParent Node) {
	if child == nil {
		return
	}
	if pn, ok := child.(passthroughNode); ok {
		pn.setDOMParent(domParent)
		pn.setVDOMParent(vdomParent)
		if _, isProv := child.(providerInstance); isProv || child.TagName() == "#fragment" {
			for _, grandChild := range child.Children() {
				bindChild(grandChild, domParent, child)
			}
		}
	} else if p, ok := child.(interface{ setVDOMParent(Node) }); ok {
		p.setVDOMParent(vdomParent)
	}
}

func getVDOMParent(n Node) Node {
	if n == nil {
		return nil
	}
	if pn, ok := n.(interface{ getVDOMParent() Node }); ok {
		return pn.getVDOMParent()
	}
	return nil
}

func isPassthroughVDOMNode(n Node) bool {
	if n == nil {
		return false
	}
	_, ok := n.(passthroughNode)
	return ok
}

func collectChildrenRealNodes(children []Node) []HostNode {
	count := 0
	for _, child := range children {
		if child != nil {
			count += len(child.(nodeInternal).realNodes())
		}
	}
	if count == 0 {
		return nil
	}
	reals := make([]HostNode, 0, count)
	for _, child := range children {
		if child != nil {
			reals = append(reals, child.(nodeInternal).realNodes()...)
		}
	}
	return reals
}

func updateAncestorRefs(n Node) {
	curr := getVDOMParent(n)
	for curr != nil {
		switch p := curr.(type) {
		case componentInstance:
			rendered := p.Rendered()
			if rendered != nil {
				if ni, ok := rendered.(nodeInternal); ok {
					p.setRefs(ni.realNodes())
				} else {
					p.setRefs(nil)
				}
			} else {
				p.setRefs(nil)
			}
		case *fragmentNode:
			p.refs = collectChildrenRealNodes(p.children)
		case *ErrorBoundaryNode:
			p.refs = collectChildrenRealNodes(p.children)
		case providerInstance:
			p.setRefs(collectChildrenRealNodes(p.Children()))
		default:
			return
		}
		curr = getVDOMParent(curr)
	}
}

func resolveDOMAnchor(comp Node, parentEl hostParent, realNodes []HostNode) HostNode {
	if len(realNodes) > 0 {
		last := realNodes[len(realNodes)-1]
		if last != nil && parentEl.contains(last) {
			return parentEl.root.host.NextSiblingOf(last)
		}
	}
	if getVDOMParent(comp) != nil {
		return findNextVDOMSiblingDOMNode(comp, parentEl)
	}
	if c, ok := comp.(componentInstance); ok {
		if anchor := c.getDOMAnchor(); anchor != nil && parentEl.contains(anchor) {
			return anchor
		}
	}
	return nil
}

func findNextVDOMSiblingDOMNode(target Node, parentEl hostParent) HostNode {
	curr := target
	for curr != nil {
		parent := getVDOMParent(curr)
		if parent == nil {
			return nil
		}
		children := parent.Children()
		found := false
		for _, sibling := range children {
			if !found {
				if sibling == curr {
					found = true
				}
				continue
			}
			if sibling == nil {
				continue
			}
			if anchor := firstMountedDOMNode(sibling, parentEl); anchor != nil {
				return anchor
			}
		}
		if !isPassthroughVDOMNode(parent) {
			return nil
		}
		curr = parent
	}
	return nil
}

func firstMountedDOMNode(n Node, parentEl hostParent) HostNode {
	if n == nil {
		return nil
	}
	if ni, ok := n.(nodeInternal); ok {
		for _, r := range ni.realNodes() {
			if r != nil && parentEl.contains(r) {
				return r
			}
		}
	}
	if !isPassthroughVDOMNode(n) {
		return nil
	}
	for _, child := range n.Children() {
		if anchor := firstMountedDOMNode(child, parentEl); anchor != nil {
			return anchor
		}
	}
	return nil
}

func unwrapNode(n dom.Node) dom.Node {
	if n == nil {
		return nil
	}
	curr := n
	for {
		if u := curr.Unwrap(); u != nil && u != curr {
			curr = u
		} else {
			break
		}
	}
	return curr
}
