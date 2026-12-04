package dom

import (
	"iter"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/style"
)

// Element is the concrete, exported implementation of Element.
type Element struct {
	BaseNode
	tagName    string
	id         string
	class      string
	attributes map[string]string // Lazily allocated
	uaRoot     dom.Node          // closed UA shadow subtree root; nil by default (ADR-009)
	scroll     *ScrollState

	dirtyStyle bool
	hovered    bool
	active     bool

	tabIndex    int
	hasTabIndex bool

	inDefaultStyle   bool
	inRawStyle       bool
	inIntrinsicStyle bool
}

type ScrollState struct {
	X, Y float32
}

// Compile-time assertion.
var _ dom.Element = (*Element)(nil)

// NewElement allocates an element with the given tag name and owner document.
// If self is nil, the element's self pointer defaults to itself.
func NewElement(doc dom.Document, tag string, self dom.Node) *Element {
	return newElement(tag, doc, self)
}

// newElement allocates an element with the given tag name and owner document.
func newElement(tag string, doc dom.Document, self dom.Node) *Element {
	e := &Element{tagName: tag}
	e.ownerDocument = doc
	e.self = e // self is always the raw *Element for DOM dispatch
	if self != nil {
		e.outer = self // outer is the user-visible wrapper (for identity resolution)
	} else {
		e.outer = e // outer defaults to self when no wrapper
	}
	e.kind = dom.KindElement
	e.name = tag
	return e
}

// asBase returns the underlying *BaseNode.
func (e *Element) asBase() *BaseNode { return &e.BaseNode }

// TagName returns the tag name.
func (e *Element) TagName() string { return e.tagName }

// ID returns the element's identifier.
func (e *Element) ID() string { return e.id }

// Class returns the element's classification.
func (e *Element) Class() string { return e.class }

// SetClass sets the element's classification.
func (e *Element) SetClass(class string) { e.class = class }

// SetID sets the element's identifier. Registry maintenance
// when the node is disconnected only the stored id field is
// updated; the identity registry is touched only when the node is connected.
func (e *Element) SetID(id string) {
	if e.id == id {
		return
	}
	r, hasReg := e.ownerDocument.(idRegistrar)
	if hasReg && e.connected && e.id != "" {
		r.unregisterID(e.id)
	}
	e.id = id
	if hasReg && e.connected && id != "" {
		// Use self for registration so wrappers are registered.
		if el, ok := e.self.(dom.Element); ok {
			r.registerID(id, el)
		}
	}
}

func (e *Element) Attribute(name string) (string, bool) {
	switch name {
	case "id":
		return e.id, e.id != ""
	case "class":
		return e.class, e.class != ""
	}
	if e.attributes == nil {
		return "", false
	}
	val, ok := e.attributes[name]
	return val, ok
}

func (e *Element) SetAttribute(name, value string) {
	switch name {
	case "id":
		e.SetID(value)
		return
	case "class":
		e.SetClass(value)
		return
	}
	if e.attributes == nil {
		e.attributes = make(map[string]string)
	}
	if e.attributes[name] == value {
		return
	}
	e.attributes[name] = value
	e.MarkNeedsSync()
}

func (e *Element) RemoveAttribute(name string) {
	switch name {
	case "id":
		e.SetID("")
		return
	case "class":
		e.SetClass("")
		return
	}
	if e.attributes == nil {
		return
	}
	if _, ok := e.attributes[name]; !ok {
		return
	}
	delete(e.attributes, name)
	e.MarkNeedsSync()
}

func (e *Element) HasAttribute(name string) bool {
	switch name {
	case "id":
		return e.id != ""
	case "class":
		return e.class != ""
	}
	if e.attributes == nil {
		return false
	}
	_, ok := e.attributes[name]
	return ok
}

func (e *Element) EachAttribute(fn func(name, value string) bool) {
	if e.id != "" {
		if !fn("id", e.id) {
			return
		}
	}
	if e.class != "" {
		if !fn("class", e.class) {
			return
		}
	}
	for k, v := range e.attributes {
		if k == "id" || k == "class" {
			continue
		}
		if !fn(k, v) {
			return
		}
	}
}

// ReplaceWith replaces this element with the given nodes.
func (e *Element) ReplaceWith(nodes ...dom.Node) dom.Element {
	parent := e.parent
	if parent == nil {
		return e
	}
	ref := e.next
	parent.RemoveChild(e.self)
	for _, n := range nodes {
		parent.InsertBefore(n, ref)
	}
	return e
}

// ChildNodes (from dom.Node) is implemented by BaseNode.

// Children is a helper that returns only Element children.
// Deprecated: use ChildNodes() and filter by kind.
func (e *Element) Children() iter.Seq[dom.Node] {
	return e.ChildNodes()
}

// IntrinsicStyle returns the UA-mandated sparse style for this element.
// It delegates to the user-visible wrapper (outer) if it's a specialized implementation.
func (e *Element) IntrinsicStyle() style.Style {
	if e.inIntrinsicStyle {
		return style.S()
	}
	e.inIntrinsicStyle = true

	var res style.Style
	if e.outer != nil && e.outer != e {
		type intrinsicProvider interface {
			IntrinsicStyle() style.Style
		}
		if p, ok := e.outer.(intrinsicProvider); ok {
			res = p.IntrinsicStyle()
		}
	}
	e.inIntrinsicStyle = false
	return res
}

func (e *Element) RawStyle() style.Style {
	if e.inRawStyle {
		return style.S()
	}
	e.inRawStyle = true

	var res style.Style
	if e.outer != nil && e.outer != e {
		type rawProvider interface {
			RawStyle() style.Style
		}
		if p, ok := e.outer.(rawProvider); ok {
			res = p.RawStyle()
		}
	}
	e.inRawStyle = false
	return res
}

func (e *Element) DefaultStyle() style.Style {
	if e.inDefaultStyle {
		return style.S()
	}
	e.inDefaultStyle = true

	var res style.Style
	if e.outer != nil && e.outer != e {
		type defaultProvider interface {
			DefaultStyle() style.Style
		}
		if p, ok := e.outer.(defaultProvider); ok {
			res = p.DefaultStyle()
		}
	}
	e.inDefaultStyle = false
	return res
}

func (e *Element) IsDirtyStyle() bool { return e.dirtyStyle }

func (e *Element) MarkStyleDirty() {
	if e.dirtyStyle {
		return
	}
	e.dirtyStyle = true
	// Propagate ChildNeedsStyle up.
	if p := e.parent; p != nil {
		asBase(p).MarkStyleChildDirty()
	}

	// ADR-009: Propagate to host.
	if e.inUASubtree && e.outer != nil {
		asBase(e.outer).MarkStyleChildDirty()
	}
}

func (e *Element) ClearDirtyStyle() {
	e.dirtyStyle = false
}

func (e *Element) ClearStyleFlags() {
	e.dirtyStyle = false
	e.childNeedsStyle = false
}

func (e *Element) hasConditionalRules() bool {
	if raw := e.RawStyle(); raw.HasPseudoRules() || raw.HasMediaRules() {
		return true
	}
	return e.DefaultStyle().HasPseudoRules()
}

func (e *Element) IsHovered() bool { return e.hovered }

func (e *Element) SetHovered(v bool) {
	if e.hovered == v {
		return
	}
	e.hovered = v
	if e.hasConditionalRules() {
		e.MarkStyleDirty()
	}
}

func (e *Element) IsActive() bool { return e.active }

func (e *Element) SetActive(v bool) {
	if e.active == v {
		return
	}
	e.active = v
	if e.hasConditionalRules() {
		e.MarkStyleDirty()
	}
}

// AttachUARoot attaches root as the closed UA shadow subtree for this host.
// See dom.Element.AttachUARoot for the full contract.
func (e *Element) AttachUARoot(root dom.Node) {
	if e.uaRoot != nil {
		panic("dom: AttachUARoot called more than once on the same element")
	}
	if root == nil {
		return
	}
	e.uaRoot = root
	// Propagate the host's outer pointer (user-visible wrapper) onto every
	// node in the UA subtree. This ensures event.Target() and identity
	// queries collapse to the host (ADR-0036).
	host := e.outer
	setOuterRecursive(root, host)
	if d, ok := e.ownerDocument.(*Document); ok && d != nil {
		d.InvalidatePreorderCache()
	}
	// Mark the host so the engine syncs the new subtree on the next frame.
	e.MarkNeedsSync()
}

// UARoot returns the closed UA shadow subtree root, or nil.
func (e *Element) UARoot() dom.Node { return e.uaRoot }

func (e *Element) Scroll() (x, y float32) {
	if e.scroll == nil {
		return 0, 0
	}
	return e.scroll.X, e.scroll.Y
}

func (e *Element) ScrollTo(x, y float32) {
	if e.scroll == nil {
		e.scroll = &ScrollState{}
	}

	if doc := e.OwnerDocument(); doc != nil {
		if view := doc.DefaultView(); view != nil {
			maxSX, maxSY := view.GetMaxScroll(e.self)
			isCursorProvider := e.ProvidesCursor()
			if !isCursorProvider {
				x = max(0, min(x, maxSX))
				y = max(0, min(y, maxSY))
			}
		}
	}

	dx := x - e.scroll.X
	dy := y - e.scroll.Y
	if dx == 0 && dy == 0 {
		return
	}
	e.scroll.X = x
	e.scroll.Y = y
	e.MarkNeedsScrollSync()

	// Dispatch event.EventScroll.
	ev := event.NewScrollEvent(x, y, dx, dy)

	// Build the ancestor path for dispatch (root -> target).
	var path []event.EventTarget
	for p := e.self; p != nil; p = p.Parent() {
		path = append(path, p)
	}
	// Reverse the path.
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}

	dispatcher := event.NewDispatcher()
	dispatcher.Dispatch(ev, path)
}

func (e *Element) ScrollBy(dx, dy float32) {
	x, y := e.Scroll()
	e.ScrollTo(x+dx, y+dy)
}

func (e *Element) ScrollCursorIntoView() {
	// Base implementation is a no-op. Elements with a cursor (input, textarea)
	// override this to ensure the caret remains visible after layout.
}

func (e *Element) ProvidesCursor() bool {
	return e.tagName == "input" || e.tagName == "textarea"
}

func (e *Element) GetBoundingClientRect() (geom.Rect, bool) {
	if doc := e.OwnerDocument(); doc != nil {
		if view := doc.DefaultView(); view != nil {
			return view.GetBoundingClientRect(e.self)
		}
	}
	return geom.Rect{}, false
}

// setOuterRecursive walks the subtree rooted at n and sets the self/outer
// back-pointer of every node to outer. This implements the ADR-0036 identity
// propagation required for UA shadow subtrees (ADR-009).
func setOuterRecursive(n dom.Node, outer dom.Node) {
	if n == nil {
		return
	}
	if b := asBase(n); b != nil {
		b.outer = outer
		b.inUASubtree = true
	}
	for child := range n.ChildNodes() {
		setOuterRecursive(child, outer)
	}
}

func isFocusableByDefault(tag string) bool {
	return tag == "button" || tag == "input" || tag == "textarea" || tag == "checkbox" || tag == "radio" || tag == "select"
}

func (e *Element) IsFocusable() bool {
	if e.hasTabIndex {
		return true
	}
	return isFocusableByDefault(e.tagName)
}

func (e *Element) TabIndex() int {
	if e.hasTabIndex {
		return e.tabIndex
	}
	if isFocusableByDefault(e.tagName) {
		return 0
	}
	return -1
}

func (e *Element) SetTabIndex(index int) {
	e.tabIndex = index
	e.hasTabIndex = true
}

func (e *Element) Focus() {
	if doc := e.ownerDocument; doc != nil {
		if e.outer != nil {
			if el, ok := e.outer.(dom.Element); ok {
				doc.Focus(el)
				return
			}
		}
		doc.Focus(e)
	}
}

func (e *Element) Blur() {
	if doc := e.ownerDocument; doc != nil {
		target := dom.Element(e)
		if e.outer != nil {
			if el, ok := e.outer.(dom.Element); ok {
				target = el
			}
		}
		if doc.IsFocused(target) {
			doc.Focus(nil)
		}
	}
}
