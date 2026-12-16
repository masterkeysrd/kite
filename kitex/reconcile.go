package kitex

import kitelog "github.com/masterkeysrd/kite/core/log"

// reconcileTree stages a complete root request. A later sibling may panic,
// so even a successful branch must leave attached output intact until commit.
func (r *Root) reconcileTree(next Node) {
	if next != nil && r.host.IsClosed() {
		return
	}
	if r.tree != nil && !r.tree.matches(next) {
		r.tree.flags |= removed
		r.retired, r.tree = r.tree, nil
	}
	if next == nil {
		return
	}
	if r.tree == nil {
		r.tree = newInstance(nil, hostParent{r, r.container}, next)
	}
	r.tree.apply(next)
}

func (i *instance) drop(child *instance) {
	child.flags |= removed
	i.deletions = append(i.deletions, child)
	i.flags |= deletion
	i.markPlacement()
}

// Deletions also need placement. Mark only the path to structural changes
// so a reordered parent need not scan all its descendants for more moves.
func (i *instance) markPlacement() {
	i.flags |= placement
	for p := i.parent; p != nil && p.flags&childPlacement == 0; p = p.parent {
		p.flags |= childPlacement
	}
}

// markPath makes a direct dirty render reachable by commit. An earlier update
// in the batch may already have removed an ancestor of this work item.
func (i *instance) markPath() bool {
	for p := i; p != nil; p = p.parent {
		if p.flags&removed != 0 {
			return false
		}
		p.flags |= visited
	}
	return true
}

// matches checks identity within a candidate slot, not descriptor equality.
func (i *instance) matches(n Node) bool {
	// Text has neither keys nor subtypes, so its concrete type settles both checks.
	if i.kind == textKind && i.node != nil {
		if _, ok := n.(*textNode); ok {
			return true
		}
	}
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

// apply renders an already matched occurrence without publishing host changes.
func (i *instance) apply(n Node) {
	old := i.node
	if old == n && (i.component == nil || !i.component.dirty.Load()) {
		return
	}
	i.node = n
	i.flags |= visited
	switch i.kind {
	case textKind:
		d := n.(*textNode)
		if old == nil {
			i.ref = i.host.root.host.NewText(d.content)
		} else if old.(*textNode).content != d.content {
			i.flags |= update
		}
	case elementKind:
		d := n.(hostElement)
		if old == nil {
			i.ref = d.create(i.host.root.host)
		}
		if i.ref != nil {
			i.flags |= update
			if d.hostRef() != nil || old != nil && old.(hostElement).hostRef() != nil {
				i.flags |= refChange
			}
			i.reconcileChildren(d.Children())
		}
	case componentKind:
		if old == nil {
			c := &componentState{owner: i.host.root, mount: i}
			c.ref.node = c
			i.component = c
		}
		i.component.update(n.(componentDefinition), old)
	case providerKind:
		d := n.(providerDescriptor)
		d.provide(i, old)
		i.reconcileChildren(d.Children())
	case boundaryKind:
		if old == nil {
			i.boundary = &boundaryState{mount: i}
		}
		i.boundary.update(old)
	case fragmentKind:
		i.reconcileChildren(n.Children())
	case emptyKind:
	}
}

// reconcileChildren reuses the existing slots when order and types match.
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
		i.markPlacement()
	}
	for k, child := range i.children {
		if child != nil {
			child.apply(nodes[k])
		}
	}
}

// matchChildren consumes each old slot once. Unclaimed children stay alive
// until commit so a failed render cannot tear down visible output.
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
			child = newInstance(i, p, n)
		}
		child.slot = k
		i.children[k] = child
	}
	for _, c := range old {
		if c != nil {
			i.drop(c)
		}
	}
	clear(old)
	clear(i.keyed)
}

// matchEdges preserves stable prefixes and suffixes across insertions and deletions.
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
