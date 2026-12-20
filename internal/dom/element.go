package dom

import (
	"iter"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

// Element is the concrete, exported implementation of Element.
type Element struct {
	conditionalStyle bool
	custom           bool
	BaseNode
	tagName    string
	id         string
	class      string
	attributes map[string]string // Lazily allocated
	uaRoot     dom.Node          // closed UA shadow subtree root; nil by default (ADR-009)
	scroll     *ScrollState
	loopCache  LoopCache

	dirtyStyle bool
	hovered    bool
	active     bool

	tabIndex    int
	hasTabIndex bool
}

// LoopCache tracks a container's queue independently of DOM reads.
type LoopCache interface {
	Loop
	// SetLoop publishes the new owner during setup or adoption on the DOM loop.
	SetLoop(Loop)
}

// TrackLoop installs a cache during setup or on the document loop. Roots on
// the same container share the cache so adoption updates every reader.
func TrackLoop(container dom.Element, cache LoopCache) Loop {
	doc := container.OwnerDocument()
	el, _ := AsDirtyElement(container).(*Element)
	if el != nil && el.loopCache != nil {
		return el.loopCache
	}
	if doc != nil {
		cache.SetLoop(LoopFor(doc))
	}
	if el != nil {
		el.loopCache = cache
	}
	return cache
}

type ScrollState struct {
	X, Y float32
}

// Compile-time assertion.
var _ dom.Element = (*Element)(nil)

// NewElement allocates an element with the given tag name and owner document.
// If self is nil, the element's self pointer defaults to itself.
func NewElement(doc dom.Document, tag string, self dom.Node) *Element {
	if d, ok := doc.(*Document); ok {
		d.assertMutable()
	}

	return newElement(tag, doc, self)
}

// NewCustomElement creates storage for an author-defined port element.
func NewCustomElement(doc dom.Document, tag string, self dom.Element) ElementStorage {
	el := NewElement(doc, tag, self)
	el.custom = true

	return el
}

// IsCustom reports whether the element must skip the control-only intrinsic layer.
func IsCustom(n dom.Node) bool {
	el, ok := AsDirtyElement(n).(*Element)

	return ok && el.custom
}

// newElement allocates an element with the given tag name and owner document.
func newElement(tag string, doc dom.Document, self dom.Node) *Element {
	e := &Element{tagName: tag}
	e.ownerDocument = doc
	if self == nil {
		self = e
	}
	e.self = self
	e.kind = dom.KindElement
	e.name = tag
	return e
}

// asBase returns the underlying *BaseNode.
func (e *Element) asBase() *BaseNode { return &e.BaseNode }

func (e *Element) inner() dom.Node { return e }

// TagName returns the tag name.
func (e *Element) TagName() string {
	e.assertInTask()
	return e.tagName
}

// ID returns the element's identifier.
func (e *Element) ID() string {
	e.assertInTask()
	return e.id
}

// Class returns the element's classification.
func (e *Element) Class() string {
	e.assertInTask()
	return e.class
}

// SetClass sets the element's classification.
func (e *Element) SetClass(class string) {
	e.assertMutable()
	e.class = class
}

// SetID indexes connected public elements by their created identity. Kitex
// applies IDs after attachment, so lookup must agree with a DOM walk.
func (e *Element) SetID(id string) {
	e.assertMutable()
	if e.id == id {
		return
	}
	old := e.id
	e.id = id
	if !e.connected || e.inUASubtree {
		return
	}
	r, ok := e.ownerDocument.(idRegistrar)
	if !ok {
		return
	}
	outer := e.self.(dom.Element)
	if old != "" {
		r.unregisterID(old, outer)
	}
	if id != "" {
		r.registerID(id, outer)
	}
}

func (e *Element) Attribute(name string) (string, bool) {
	e.assertInTask()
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
	e.assertMutable()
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
	e.assertMutable()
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
	e.assertInTask()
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
	e.assertInTask()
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
	e.assertMutable()
	self := e.self.(dom.Element)
	if parent := e.parent; parent != nil {
		ref := e.next
		parent.RemoveChild(self)
		for _, n := range nodes {
			parent.InsertBefore(n, ref)
		}
	}

	return self
}

// ChildNodes (from dom.Node) is implemented by BaseNode.

// Children is a helper that returns only Element children.
// Deprecated: use ChildNodes() and filter by kind.
func (e *Element) Children() iter.Seq[dom.Node] {
	e.assertInTask()
	return e.ChildNodes()
}

func (e *Element) IsDirtyStyle() bool {
	e.assertInTask()
	return e.dirtyStyle
}

func (e *Element) MarkStyleDirty() {
	e.assertInTask()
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
	e.assertInTask()
	e.dirtyStyle = false
}

func (e *Element) ClearStyleFlags() {
	e.assertInTask()
	e.dirtyStyle = false
	e.childNeedsStyle = false
}

func (e *Element) SetConditionalStyle(v bool) {
	e.assertInTask()
	e.conditionalStyle = v
}

func (e *Element) IsHovered() bool {
	e.assertInTask()
	return e.hovered
}

func (e *Element) SetHovered(v bool) {
	e.assertMutable()
	if e.hovered == v {
		return
	}
	e.hovered = v
	if e.conditionalStyle {
		e.MarkStyleDirty()
	}
}

func (e *Element) IsActive() bool {
	e.assertInTask()
	return e.active
}

func (e *Element) SetActive(v bool) {
	e.assertMutable()
	if e.active == v {
		return
	}
	e.active = v
	if e.conditionalStyle {
		e.MarkStyleDirty()
	}
}

// AttachUARoot installs a control's closed subtree during construction.
// The root belongs to the same document. A second attachment panics.
func AttachUARoot(control dom.Element, root dom.Node) {
	e := AsDirtyElement(control).(*Element)
	e.assertMutable()
	if e.uaRoot != nil {
		panic("dom: AttachUARoot called more than once on the same element")
	}
	if root == nil {
		return
	}
	e.uaRoot = root
	setOuterRecursive(root, e.self)
	if d, ok := e.ownerDocument.(*Document); ok && d != nil {
		d.InvalidatePreorderCache()
	}
	// Mark the host so the engine syncs the new subtree on the next frame.
	e.MarkNeedsSync()
}

func (e *Element) Scroll() (x, y float32) {
	e.assertInTask()
	if e.scroll == nil {
		return 0, 0
	}
	return e.scroll.X, e.scroll.Y
}

func (e *Element) ScrollTo(x, y float32) {
	e.assertMutable()
	e.scrollTo(x, y)
}

// ApplyLayoutScroll corrects offsets after reflow or caret movement without
// calling an author override while the fragment tree is being updated.
func ApplyLayoutScroll(el dom.Element, x, y float32) {
	e := AsDirtyElement(el).(*Element)
	e.assertInTask()
	e.scrollTo(x, y)
}

func (e *Element) scrollTo(x, y float32) {
	if e.scroll == nil {
		e.scroll = &ScrollState{}
	}

	if layout := dom.LayoutOf(e); layout != nil {
		maxSX, maxSY := layout.MaxScroll(e.self)
		owner, hasCaret := e.self.(dom.CaretOwner)
		isCursorProvider := !e.inUASubtree && hasCaret && owner.ProvidesCursor()
		if !isCursorProvider {
			x = max(0, min(x, maxSX))
			y = max(0, min(y, maxSY))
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

	if r := runtimeFor(e.ownerDocument); r != nil {
		r.Scrolled(e.self, geom.Point{X: x, Y: y}, geom.Point{X: dx, Y: dy})
	}
}

func (e *Element) ScrollBy(dx, dy float32) {
	e.assertMutable()
	x, y := e.Scroll()
	e.ScrollTo(x+dx, y+dy)
}

func (e *Element) GetBoundingClientRect() (geom.Rect, bool) {
	e.assertInTask()
	if layout := dom.LayoutOf(e); layout != nil {
		return layout.BoundingClientRect(e.self)
	}
	return geom.Rect{}, false
}

// setOuterRecursive records the visible control without changing node identity.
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
	e.assertInTask()
	if e.hasTabIndex {
		return true
	}
	return isFocusableByDefault(e.tagName)
}

func (e *Element) TabIndex() int {
	e.assertInTask()
	if e.hasTabIndex {
		return e.tabIndex
	}
	if isFocusableByDefault(e.tagName) {
		return 0
	}
	return -1
}

func (e *Element) SetTabIndex(index int) {
	e.assertMutable()
	e.tabIndex = index
	e.hasTabIndex = true
}

func (e *Element) Focus() {
	e.assertMutable()
	if r := runtimeFor(e.ownerDocument); r != nil {
		r.RequestFocus(e.visible().(dom.Element))
	}
}

func (e *Element) Blur() {
	e.assertMutable()
	r := runtimeFor(e.ownerDocument)
	if r != nil && e.ownerDocument.IsElementFocused(e.visible().(dom.Element)) {
		r.RequestFocus(nil)
	}
}
