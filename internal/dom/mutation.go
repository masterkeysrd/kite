package dom

import "github.com/masterkeysrd/kite/core/dom"

// Prepend moves nodes to the beginning of the child list.
func (p *parentNode) Prepend(nodes ...dom.Node) {
	p.assertMutable()
	child := p.convert(nodes)
	if child != nil && child.self != p.firstChild {
		p.insert(child, p.firstChild)
	}
}

// Append moves nodes to the end of the child list.
func (p *parentNode) Append(nodes ...dom.Node) {
	p.assertMutable()
	if child := p.convert(nodes); child != nil {
		p.insert(child, nil)
	}
}

// ReplaceChildren transfers nodes after removing the existing children.
func (p *parentNode) ReplaceChildren(nodes ...dom.Node) {
	p.assertMutable()
	child := p.convert(nodes)
	batch := p.beginBatch(nil, nil)
	defer batch.flush()

	for p.firstChild != nil {
		p.detach(treeNode(p.firstChild))
	}
	p.insert(child, nil)
}

// Before moves nodes before this node, skipping siblings being moved.
func (b *BaseNode) Before(nodes ...dom.Node) {
	b.assertMutable()
	if parent := asBase(b.parent); parent != nil {
		ref := viableSibling(b.self, nodes)
		if child := parent.convert(nodes); child != nil {
			parent.insert(child, ref)
		}
	}
}

// After moves nodes after this node, skipping siblings being moved.
func (b *BaseNode) After(nodes ...dom.Node) {
	b.assertMutable()
	if parent := asBase(b.parent); parent != nil {
		ref := viableSibling(b.next, nodes)
		if child := parent.convert(nodes); child != nil {
			parent.insert(child, ref)
		}
	}
}

// Remove detaches the node if it has a parent.
func (b *BaseNode) Remove() {
	b.assertMutable()
	if b.parent != nil {
		b.parent.RemoveChild(b.self)
	}
}

func (b *BaseNode) replaceWith(nodes []dom.Node) {
	b.assertMutable()
	parent := asBase(b.parent)
	if parent == nil {
		return
	}

	ref := viableSibling(b.next, nodes)
	child := parent.convert(nodes)
	if child == b {
		return
	}

	batch := parent.beginBatch(b.prev, ref)
	defer batch.flush()

	if child != nil && child.kind == dom.KindDocumentFragment {
		if asBase(b.parent) == parent {
			parent.detach(b)
		}
		parent.insert(child, ref)

		return
	}
	if asBase(b.parent) == parent {
		parent.self.RemoveChild(b.self)
	}
	if child != nil {
		parent.self.InsertBefore(child.self, ref)
	}
}

func viableSibling(ref dom.Node, nodes []dom.Node) dom.Node {
	for ref != nil {
		moving := false
		for _, node := range nodes {
			if Identity(node) == ref {
				moving = true
				break
			}
		}
		if !moving {
			break
		}
		ref = ref.NextSibling()
	}

	return ref
}

func (b *BaseNode) validateInsertion(child *BaseNode) {
	child.assertMutable()
	if b.kind == dom.KindText || child.kind == dom.KindDocument {
		panic(dom.HierarchyRequestError)
	}
	if child.inUASubtree && (!b.inUASubtree || b.outer != child.outer) {
		panic(dom.HierarchyRequestError)
	}
	if child.connected && child.ownerDocument != b.ownerDocument {
		panic(dom.WrongDocumentError)
	}

	for ancestor := b; ancestor != nil; ancestor = asBase(ancestor.parent) {
		if ancestor == child || asBase(ancestor.outer) == child {
			panic(dom.HierarchyRequestError)
		}
	}
}

func (b *BaseNode) convert(nodes []dom.Node) *BaseNode {
	for _, node := range nodes {
		b.validateInsertion(treeNode(node))
	}
	switch len(nodes) {
	case 0:
		return nil
	case 1:
		return treeNode(nodes[0])
	}

	group := b.ownerDocument.CreateDocumentFragment()
	for _, node := range nodes {
		group.AppendChild(node)
	}

	return treeNode(group)
}

// insert links child, or a fragment's children, before ref. Observers get one
// childList record, or the active batch collects the added nodes.
func (b *BaseNode) insert(child *BaseNode, ref dom.Node) {
	if child == nil {
		b.notifyStructureChange()

		return
	}
	if parent := asBase(child.parent); parent != nil {
		parent.RemoveChild(child.self)
	}
	child.adopt(b.ownerDocument)

	reg := b.observerRegistry()
	previous := b.insertionPrevious(ref)
	first, added := b.linkAll(child, ref, reg != nil)
	b.notifyStructureChange()
	if reg != nil {
		reg.noteInsertion(b, added, previous, ref)
	}

	if d, ok := b.ownerDocument.(*Document); ok && b.connected {
		for node := first; node != nil && node != ref; node = node.NextSibling() {
			d.attachWalk(b.self, node)
		}
	}
}

// linkAll links child, or each child of a fragment, before ref. It returns
// the first linked node and, when track is set, every linked node.
func (b *BaseNode) linkAll(child *BaseNode, ref dom.Node, track bool) (dom.Node, []dom.Node) {
	if child.kind != dom.KindDocumentFragment {
		b.linkBefore(child, ref)
		if track {
			return child.self, []dom.Node{child.self}
		}

		return child.self, nil
	}

	var added []dom.Node
	first := child.firstChild
	for child.firstChild != nil {
		item := treeNode(child.firstChild)
		if track {
			added = append(added, item.self)
		}
		child.unlink(item)
		b.linkBefore(item, ref)
	}
	child.MarkNeedsSync()

	return first, added
}
