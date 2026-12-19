package dom

import (
	"iter"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
)

var _ dom.Node = (*BaseNode)(nil)

type BaseNode struct {
	Target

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

// asBase returns the underlying *BaseNode for any dom.Node produced by this package.
func asBase(n any) *BaseNode {
	if b, ok := n.(interface{ asBase() *BaseNode }); ok {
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
	DispatchEvent(b.self, ev)

	return !ev.DefaultPrevented()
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
		for n := b.firstChild; n != nil; {
			next := n.NextSibling()
			if !yield(n) {
				return
			}
			n = next
		}
	}
}

func (b *BaseNode) AppendChild(child dom.Node) dom.Node {
	b.assertMutable()

	return b.InsertBefore(child, nil)
}

func (b *BaseNode) InsertBefore(newChild, ref dom.Node) dom.Node {
	b.assertMutable()
	if b.kind == dom.KindText {
		panic("dom: text node does not support children")
	}

	newBase := treeNode(newChild)
	if newBase == b {
		panic("dom: cannot insert a node into itself")
	}

	var refBase *BaseNode
	if ref != nil {
		refBase = treeNode(ref)
		if asBase(refBase.parent) != b {
			panic("dom: reference node is not a child of this node")
		}
		if refBase == newBase {
			return newBase.self
		}
		ref = refBase.self
	}

	newChild = newBase.self
	if newChild.OwnerDocument() != b.ownerDocument {
		if newChild.IsConnected() {
			panic("dom: cross-document insertion of connected nodes is forbidden")
		}
		newBase.adopt(b.ownerDocument)
	}

	if p := newBase.parent; p != nil {
		asBase(p).RemoveChild(newChild)
	}
	newBase.parent = b.self
	if b.inUASubtree {
		setOuterRecursive(newChild, b.outer)
	}

	if ref == nil {
		b.linkLast(newChild, newBase)
	} else {
		newBase.prev = refBase.prev
		newBase.next = ref
		if refBase.prev != nil {
			asBase(refBase.prev).next = newChild
		} else {
			b.firstChild = newChild
		}
		refBase.prev = newChild
	}

	// Trigger attach walk if connected.
	if b.connected {
		if w, ok := b.ownerDocument.(interface {
			attachWalk(parent dom.Node, child dom.Node)
		}); ok {
			w.attachWalk(b.self, newChild)
		}
	}

	// Propagate style dirty state to the new parent.
	if de := AsDirtyElement(newChild); de != nil && de.IsDirtyStyle() {
		b.MarkStyleChildDirty()
	} else if dn := AsDirty(newChild); dn != nil && dn.HasDirtyStyleChild() {
		b.MarkStyleChildDirty()
	}

	b.notifyStructureChange()
	return newChild
}

func (b *BaseNode) RemoveChild(child dom.Node) dom.Node {
	b.assertMutable()
	cBase := treeNode(child)
	if asBase(cBase.parent) != b {
		panic("dom: node to be removed is not a child of this node")
	}
	child = cBase.self

	// Trigger detach walk if connected.
	if b.connected {
		if w, ok := b.ownerDocument.(interface {
			detachWalk(parent dom.Node, child dom.Node)
		}); ok {
			w.detachWalk(b.self, child)
		}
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

	b.notifyStructureChange()
	return child
}

func (b *BaseNode) ReplaceChild(newChild, oldChild dom.Node) dom.Node {
	b.assertMutable()
	treeNode(newChild)
	ref := oldChild.NextSibling()
	removed := b.RemoveChild(oldChild)
	b.InsertBefore(newChild, ref)

	return removed
}

func (b *BaseNode) Contains(descendant dom.Node) bool {
	b.assertInTask()
	db := asBase(descendant)
	if db == nil {
		return false
	}
	for p := db; p != nil; {
		if p == b {
			return true
		}
		if p.inUASubtree && p.parent == nil && p.outer != nil {
			p = asBase(p.outer)
		} else {
			p = asBase(p.parent)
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
