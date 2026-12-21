package dom

import (
	"iter"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
)

var _ dom.Node = (*BaseNode)(nil)

type BaseNode struct {
	Target

	serial          uint64
	name            string
	kind            dom.Kind
	self            dom.Node
	outer           dom.Node
	parent          dom.Node
	next            dom.Node
	prev            dom.Node
	firstChild      dom.Node
	lastChild       dom.Node
	ownerDocument   dom.Document
	connected       bool
	needsSync       bool
	needsScrollSync bool
	childNeedsSync  bool
	childNeedsStyle bool
	inUASubtree     bool // true when this node is part of a UA shadow subtree (ADR-009)
}

// ElementStorage gives ports private node access but promotes only dom.Element publicly.
type ElementStorage interface {
	dom.Element
	backedTarget
	asBase() *BaseNode
	inner() dom.Node
}

// TextStorage gives ports private text access but promotes only dom.TextNode publicly.
type TextStorage interface {
	dom.TextNode
	backedTarget
	asBase() *BaseNode
}

func treeNode(n dom.Node) *BaseNode {
	base := asBase(n)
	if base == nil {
		panic("dom: not a Kite node; embed element.Custom to define an element")
	}

	return base
}

type backedNode interface{ asBase() *BaseNode }

// asBase returns the underlying *BaseNode for any dom.Node produced by this package.
func asBase(n any) *BaseNode {
	if b, ok := n.(backedNode); ok {
		return b.asBase()
	}

	return nil
}

// AddEventListener registers a listener while the node is mutable.
func (b *BaseNode) AddEventListener(
	typ dom.EventType,
	fn dom.Listener,
	opts ...dom.ListenerOption,
) dom.Subscription {
	b.assertMutable()
	if b.verify == nil {
		BindOwner(&b.Target, b.assertMutable)
	}

	return b.Target.AddEventListener(typ, fn, opts...)
}

// DispatchEvent runs the event synchronously on the owning document loop.
func (b *BaseNode) DispatchEvent(ev dom.Event) bool {
	b.assertMutable()
	return dispatchNode(b.self, ev, false)
}

func (b *BaseNode) MarkStyleChildDirty() {
	b.assertInTask()
	if b.childNeedsStyle {
		return
	}
	b.childNeedsStyle = true
	// Propagate up.
	for p := b.parent; p != nil; p = p.Parent() {
		pb := asBase(p)
		if pb.childNeedsStyle {
			break
		}
		pb.childNeedsStyle = true
	}

	// ADR-009: Propagate to host.
	if b.inUASubtree && b.outer != nil {
		asBase(b.outer).MarkStyleChildDirty()
	}
}

func (b *BaseNode) HasDirtyStyleChild() bool {
	b.assertInTask()
	return b.childNeedsStyle
}

func (b *BaseNode) ClearStyleFlags() {
	b.assertInTask()
	b.childNeedsStyle = false
}

func (b *BaseNode) Kind() dom.Kind {
	b.assertInTask()
	return b.kind
}

func (b *BaseNode) NodeName() string {
	b.assertInTask()
	return b.name
}

func (b *BaseNode) Parent() dom.Node {
	b.assertInTask()
	return b.parent
}

func (b *BaseNode) ParentElement() dom.Element {
	b.assertInTask()
	if el, ok := b.parent.(dom.Element); ok {
		return el
	}
	return nil
}

func (b *BaseNode) NextSibling() dom.Node {
	b.assertInTask()
	return b.next
}
func (b *BaseNode) PreviousSibling() dom.Node {
	b.assertInTask()
	return b.prev
}
func (b *BaseNode) OwnerDocument() dom.Document {
	b.assertInTask()
	return b.ownerDocument
}
func (b *BaseNode) IsConnected() bool {
	b.assertInTask()
	return b.connected
}

func (b *BaseNode) MarkNeedsSync() {
	b.assertInTask()
	if b.needsSync {
		return
	}
	b.needsSync = true
	// Propagate ChildNeedsSync up.
	for p := b.parent; p != nil; p = p.Parent() {
		pb := asBase(p)
		if pb.childNeedsSync {
			break
		}
		pb.childNeedsSync = true
	}

	// ADR-009: If this node is in a UA subtree, propagate ChildNeedsSync
	// to the host element via the outer pointer.
	if b.inUASubtree && b.outer != nil {
		asBase(b.outer).MarkNeedsSync()
	}
}

func (b *BaseNode) NeedsSync() bool {
	b.assertInTask()
	return b.needsSync
}
func (b *BaseNode) ChildNeedsSync() bool {
	b.assertInTask()
	return b.childNeedsSync
}

func (b *BaseNode) MarkNeedsScrollSync() {
	b.assertInTask()
	if b.needsScrollSync {
		return
	}
	b.needsScrollSync = true
	// Propagate ChildNeedsSync up.
	for p := b.parent; p != nil; p = p.Parent() {
		pb := asBase(p)
		if pb.childNeedsSync {
			break
		}
		pb.childNeedsSync = true
	}

	// ADR-009: If this node is in a UA subtree, propagate to the host element.
	if b.inUASubtree && b.outer != nil {
		asBase(b.outer).MarkNeedsScrollSync()
	}
}

func (b *BaseNode) NeedsScrollSync() bool {
	b.assertInTask()
	return b.needsScrollSync
}

func (b *BaseNode) ClearSyncFlags() {
	b.assertInTask()
	b.needsSync = false
	b.needsScrollSync = false
	b.childNeedsSync = false
}

func (b *BaseNode) FirstChild() dom.Node {
	b.assertInTask()
	return b.firstChild
}
func (b *BaseNode) LastChild() dom.Node {
	b.assertInTask()
	return b.lastChild
}

func (b *BaseNode) HasChildNodes() bool {
	b.assertInTask()
	return b.firstChild != nil
}

func (b *BaseNode) ChildNodes() iter.Seq[dom.Node] {
	b.assertInTask()
	return func(yield func(dom.Node) bool) {
		b.assertInTask()
		for n := b.firstChild; n != nil; {
			next := n.NextSibling()
			if !yield(n) {
				return
			}
			n = next
		}
	}
}

// IsEqualNode compares public structure and values, ignoring identity.
func (b *BaseNode) IsEqualNode(other dom.Node) bool {
	b.assertInTask()
	if other == nil || b.kind != other.Kind() || b.name != other.NodeName() {
		return false
	}
	switch b.kind {
	case dom.KindText:
		return b.self.(dom.TextNode).Data() == other.(dom.TextNode).Data()
	case dom.KindElement:
		if !equalAttributes(b.self.(dom.Element), other.(dom.Element)) {
			return false
		}
	}

	peer := other.FirstChild()
	for child := range b.ChildNodes() {
		if !child.IsEqualNode(peer) {
			return false
		}
		peer = peer.NextSibling()
	}

	return peer == nil
}

func equalAttributes(left, right dom.Element) bool {
	names := left.GetAttributeNames()
	if len(names) != len(right.GetAttributeNames()) {
		return false
	}
	for _, name := range names {
		value, _ := left.Attribute(name)
		if other, ok := right.Attribute(name); !ok || other != value {
			return false
		}
	}

	return true
}

// Normalize removes empty text and merges adjacent public text siblings.
func (b *BaseNode) Normalize() {
	b.assertMutable()
	for child := b.FirstChild(); child != nil; {
		switch {
		case child.Kind() != dom.KindText:
			child.Normalize()
		case child.(dom.TextNode).Data() == "":
			empty := child
			child = child.NextSibling()
			b.RemoveChild(empty)

			continue
		default:
			b.joinText(child.(dom.TextNode))
		}
		child = child.NextSibling()
	}
}

func (b *BaseNode) joinText(first dom.TextNode) {
	next := first.NextSibling()
	if next == nil || next.Kind() != dom.KindText {
		return
	}

	var data strings.Builder
	data.WriteString(first.Data())
	length := nodeLength(first)
	for next != nil && next.Kind() == dom.KindText {
		data.WriteString(next.(dom.TextNode).Data())
		if d, ok := b.ownerDocument.(*Document); ok {
			d.ranges.mergeText(first, next, length)
		}
		length += nodeLength(next)
		b.RemoveChild(next)
		next = first.NextSibling()
	}
	first.SetData(data.String())
}

func (b *BaseNode) AppendChild(child dom.Node) dom.Node {
	b.assertMutable()

	return b.InsertBefore(child, nil)
}

func (b *BaseNode) InsertBefore(newChild, ref dom.Node) dom.Node {
	b.assertMutable()
	child := treeNode(newChild)
	b.validateInsertion(child)
	if ref != nil {
		r := treeNode(ref)
		if asBase(r.parent) != b {
			panic(dom.NotFoundError)
		}
		if r == child {
			return child.self
		}
		ref = r.self
	}

	b.insert(child, ref)

	return child.self
}

func (b *BaseNode) linkBefore(newBase *BaseNode, ref dom.Node) {
	newChild := newBase.self
	refBase := asBase(ref)
	newBase.parent = b.self
	if b.inUASubtree {
		setOuterRecursive(newChild, b.outer)
	}

	if ref == nil {
		b.linkLast(newChild, newBase)
	} else {
		if d, ok := b.ownerDocument.(*Document); ok {
			d.ranges.insertBefore(b.self, ref)
		}
		newBase.prev = refBase.prev
		newBase.next = ref
		if refBase.prev != nil {
			asBase(refBase.prev).next = newChild
		} else {
			b.firstChild = newChild
		}
		refBase.prev = newChild
	}

	// Propagate style dirty state to the new parent.
	if de := AsDirtyElement(newChild); de != nil && de.IsDirtyStyle() {
		b.MarkStyleChildDirty()
	} else if dn := AsDirty(newChild); dn != nil && dn.HasDirtyStyleChild() {
		b.MarkStyleChildDirty()
	}
}

// RemoveChild disconnects and unlinks a direct child.
func (b *BaseNode) RemoveChild(child dom.Node) dom.Node {
	b.assertMutable()
	cBase := treeNode(child)
	if asBase(cBase.parent) != b {
		panic(dom.NotFoundError)
	}
	b.detach(cBase)
	b.notifyStructureChange()

	return cBase.self
}

func (b *BaseNode) unlink(cBase *BaseNode) {
	child := cBase.self

	// Trigger detach walk if connected.
	if b.connected {
		if d, ok := b.ownerDocument.(*Document); ok {
			d.detachWalk(b.self, child)
		}
	}

	if d, ok := b.ownerDocument.(*Document); ok {
		d.ranges.removeChild(b.self, child)
	}

	// Unlink.
	if cBase.prev != nil {
		asBase(cBase.prev).next = cBase.next
	} else {
		b.firstChild = cBase.next
	}
	if cBase.next != nil {
		asBase(cBase.next).prev = cBase.prev
	} else {
		b.lastChild = cBase.prev
	}

	cBase.parent = nil
	cBase.next = nil
	cBase.prev = nil
	cBase.connected = false
}

// ReplaceChild substitutes a node or fragment for an existing child.
func (b *BaseNode) ReplaceChild(newChild, oldChild dom.Node) dom.Node {
	b.assertMutable()
	old := treeNode(oldChild)
	if asBase(old.parent) != b {
		panic(dom.NotFoundError)
	}
	old.replaceWith([]dom.Node{newChild})

	return old.self
}

func (b *BaseNode) Contains(descendant dom.Node) bool {
	b.assertInTask()
	db := asBase(descendant)
	if db == nil {
		return false
	}
	db.assertInTask()
	for p := db; p != nil; p = asBase(p.parent) {
		if p == b {
			return true
		}
	}
	return false
}

func (b *BaseNode) TextContent() string {
	b.assertInTask()
	if b.kind == dom.KindText {
		if tn, ok := b.self.(dom.TextNode); ok {
			return tn.Data()
		}
	}
	var sb strings.Builder
	for child := range b.ChildNodes() {
		sb.WriteString(child.TextContent())
	}
	return sb.String()
}

func (b *BaseNode) notifyStructureChange() {
	b.MarkNeedsSync()
	if d, ok := b.ownerDocument.(*Document); ok && d != nil {
		d.InvalidatePreorderCache()
		d.InvalidateTextNodeCache()
	}
}

func (b *BaseNode) adopt(newDoc dom.Document) {
	b.assertMutable()
	if b.ownerDocument == newDoc {
		return
	}
	if old, ok := b.ownerDocument.(*Document); ok && b.parent == nil && len(old.ranges) > 0 {
		old.ranges.adjust(func(p boundary) boundary {
			if b.Contains(p.node) {
				return boundary{node: old}
			}

			return p
		})
	}
	b.ownerDocument = newDoc
	el, _ := AsDirtyElement(b.self).(*Element)
	if el != nil && el.loopCache != nil {
		el.loopCache.SetLoop(LoopFor(newDoc))
	}

	for n := b.firstChild; n != nil; n = n.NextSibling() {
		asBase(n).adopt(newDoc)
	}
	if el != nil && el.uaRoot != nil {
		asBase(el.uaRoot).adopt(newDoc)
	}
}

func Outer(n dom.Node) dom.Node {
	if b := asBase(n); b != nil {
		return b.visible()
	}

	return n
}

func (b *BaseNode) visible() dom.Node {
	if b.outer != nil {
		return b.outer
	}

	return b.self
}

func (b *BaseNode) linkLast(newChild dom.Node, newBase *BaseNode) {
	// Link as last child.
	newBase.prev = b.lastChild
	newBase.next = nil
	if b.lastChild != nil {
		asBase(b.lastChild).next = newChild
	} else {
		b.firstChild = newChild
	}
	b.lastChild = newChild
}
