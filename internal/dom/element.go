package dom

import (
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

// Element is the concrete, exported implementation of Element.
type Element struct {
	conditionalStyle bool
	custom           bool
	parentNode
	tagName        string
	id             string
	class          string
	attributeNames []string
	attributes     map[string]string // Lazily allocated
	uaRoot         dom.Node          // Closed UA shadow subtree root; nil by default.
	scroll         *ScrollState
	loopCache      LoopCache
	cloner         func(dom.Document) dom.Element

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

func SetActivation(storage ElementStorage, fn func(dom.Event)) {
	el := AsDirtyElement(storage).(*Element)
	el.assertMutable()
	storage.listenerStorage().activation = fn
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
	e.serial = creationOrder.Add(1)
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
	watch := e.watchAttribute("class")
	e.trackAttribute("class", class != "")
	e.class = class
	watch.commit()
}

// SetID indexes connected public elements by their created identity. Kitex
// applies IDs after attachment, so lookup must agree with a DOM walk.
func (e *Element) SetID(id string) {
	e.assertMutable()
	watch := e.watchAttribute("id")
	e.trackAttribute("id", id != "")
	e.setID(id)
	watch.commit()
}

func (e *Element) setID(id string) {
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

func (e *Element) trackAttribute(name string, present bool) {
	index := slices.Index(e.attributeNames, name)
	switch {
	case present && index < 0:
		e.attributeNames = append(e.attributeNames, name)
	case !present && index >= 0:
		e.attributeNames = slices.Delete(e.attributeNames, index, index+1)
	}
}

// Attribute returns the current value and presence, including empty values.
func (e *Element) Attribute(name string) (string, bool) {
	e.assertInTask()
	switch name {
	case "id":
		return e.id, e.id != "" || slices.Contains(e.attributeNames, name)
	case "class":
		return e.class, e.class != "" || slices.Contains(e.attributeNames, name)
	}
	val, ok := e.attributes[name]

	return val, ok
}

// SetAttribute adds or updates an attribute without reordering existing names.
func (e *Element) SetAttribute(name, value string) {
	e.assertMutable()
	if old, present := e.Attribute(name); present && old == value {
		return
	}

	if name == popoverAttribute {
		e.popoverAttributeChanging(value, true)
	}

	watch := e.watchAttribute(name)
	e.trackAttribute(name, true)
	switch name {
	case "id":
		e.setID(value)
	case "class":
		e.class = value
	default:
		if e.attributes == nil {
			e.attributes = make(map[string]string)
		}
		e.attributes[name] = value
	}
	e.MarkNeedsSync()
	watch.commit()
}

// RemoveAttribute clears the named attribute if present.
func (e *Element) RemoveAttribute(name string) {
	e.assertMutable()
	if !e.HasAttribute(name) {
		return
	}

	if name == popoverAttribute {
		e.popoverAttributeChanging("", false)
	}

	watch := e.watchAttribute(name)
	e.trackAttribute(name, false)
	switch name {
	case "id":
		e.setID("")
	case "class":
		e.class = ""
	default:
		delete(e.attributes, name)
	}
	e.MarkNeedsSync()
	watch.commit()
}

// HasAttribute reports whether name is present.
func (e *Element) HasAttribute(name string) bool {
	_, ok := e.Attribute(name)

	return ok
}

// HasAttributes reports whether the element has any attributes.
func (e *Element) HasAttributes() bool {
	e.assertInTask()

	return len(e.attributeNames) != 0
}

// GetAttributeNames returns an independent snapshot in insertion order.
func (e *Element) GetAttributeNames() []string {
	e.assertInTask()

	return slices.Clone(e.attributeNames)
}

// ToggleAttribute flips or forces presence and returns the resulting state.
func (e *Element) ToggleAttribute(name string, force ...bool) bool {
	e.assertMutable()
	present := e.HasAttribute(name)
	if len(force) != 0 && force[0] == present {
		return present
	}
	if present {
		e.RemoveAttribute(name)
	} else {
		e.SetAttribute(name, "")
	}

	return !present
}

// EachAttribute visits attributes in insertion order until fn returns false.
func (e *Element) EachAttribute(fn func(name, value string) bool) {
	e.assertInTask()
	for _, name := range e.attributeNames {
		value, _ := e.Attribute(name)
		if !fn(name, value) {
			return
		}
	}
}

// ReplaceWith replaces this element with the given nodes.
func (e *Element) ReplaceWith(nodes ...dom.Node) dom.Element {
	e.replaceWith(nodes)

	return e.self.(dom.Element)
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

	if geometry := e.geometry(); geometry != nil {
		maxSX, maxSY := geometry.MaxScroll(e.self)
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

// geometry returns the owner document's CSSOM View provider, or nil unhosted.
func (e *Element) geometry() Geometry {
	if r := runtimeFor(e.ownerDocument); r != nil {
		return r.Geometry()
	}

	return nil
}

// AriaNotify forwards an announcement to the owner document's host.
func (e *Element) AriaNotify(announcement string, opts dom.AriaNotifyOptions) {
	e.assertInTask()

	if r := runtimeFor(e.ownerDocument); r != nil {
		if host := r.Host(); host != nil {
			host.AriaNotify(announcement, opts)
		}
	}
}

func (e *Element) GetBoundingClientRect() (geom.Rect, bool) {
	e.assertInTask()

	if g := e.geometry(); g != nil {
		return g.BoundingClientRect(e.self)
	}

	return geom.Rect{}, false
}

func (e *Element) GetClientRects() []geom.Rect {
	e.assertInTask()

	if g := e.geometry(); g != nil {
		return g.ClientRects(e.self)
	}

	return nil
}

func (e *Element) ClientTop() float32 {
	top, _, _, _ := e.clientBox()

	return top
}

func (e *Element) ClientLeft() float32 {
	_, left, _, _ := e.clientBox()

	return left
}

func (e *Element) ClientWidth() float32 {
	_, _, width, _ := e.clientBox()

	return width
}

func (e *Element) ClientHeight() float32 {
	_, _, _, height := e.clientBox()

	return height
}

func (e *Element) clientBox() (top, left, width, height float32) {
	e.assertInTask()

	if g := e.geometry(); g != nil {
		return g.ClientBox(e.self.(dom.Element))
	}

	return 0, 0, 0, 0
}

func (e *Element) ScrollWidth() float32 {
	width, _ := e.scrollSize()

	return width
}

func (e *Element) ScrollHeight() float32 {
	_, height := e.scrollSize()

	return height
}

func (e *Element) scrollSize() (width, height float32) {
	e.assertInTask()

	if g := e.geometry(); g != nil {
		return g.ScrollSize(e.self.(dom.Element))
	}

	return 0, 0
}

func (e *Element) ScrollIntoView(opts dom.ScrollIntoViewOptions) {
	e.assertMutable()

	if g := e.geometry(); g != nil {
		g.ScrollIntoView(e.self.(dom.Element), opts)
	}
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
	hadIndex, old := e.hasTabIndex, e.tabIndex
	e.tabIndex = index
	e.hasTabIndex = true
	e.recordTabIndex(hadIndex, old)
}

// Draggable reports whether the "draggable" attribute is "true", ignoring
// ASCII case.
func (e *Element) Draggable() bool {
	value, _ := e.Attribute("draggable")

	return strings.EqualFold(value, "true")
}

// SetDraggable sets the "draggable" attribute to "true" or "false".
func (e *Element) SetDraggable(draggable bool) {
	if draggable {
		e.SetAttribute("draggable", "true")

		return
	}

	e.SetAttribute("draggable", "false")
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

// SetPointerCapture routes pointerID to this element from the pointer's next
// event on. A disconnected element or an unhosted document cannot capture.
func (e *Element) SetPointerCapture(pointerID int32) error {
	e.assertMutable()
	if !e.IsConnected() {
		return fmt.Errorf("setPointerCapture: element is disconnected: %w", dom.InvalidStateError)
	}

	r := runtimeFor(e.ownerDocument)
	if r == nil {
		return fmt.Errorf("setPointerCapture: document has no host: %w", dom.NotFoundError)
	}

	return r.SetPointerCapture(e.visible().(dom.Element), pointerID)
}

// ReleasePointerCapture ends this element's capture of pointerID.
func (e *Element) ReleasePointerCapture(pointerID int32) error {
	e.assertMutable()

	r := runtimeFor(e.ownerDocument)
	if r == nil {
		return fmt.Errorf("releasePointerCapture: document has no host: %w", dom.NotFoundError)
	}

	return r.ReleasePointerCapture(e.visible().(dom.Element), pointerID)
}

// HasPointerCapture reports whether this element holds or awaits pointerID.
func (e *Element) HasPointerCapture(pointerID int32) bool {
	e.assertInTask()

	r := runtimeFor(e.ownerDocument)

	return r != nil && r.HasPointerCapture(e.visible().(dom.Element), pointerID)
}
