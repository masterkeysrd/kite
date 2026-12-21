package dom

import (
	"iter"
	"slices"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/collections"
)

// idRegistrar is an unexported interface implemented by *Document.
// Element uses it (via a type assertion on ownerDocument) to maintain
// the O(1) ID map without creating an import cycle or exposing internals.
type idRegistrar interface {
	registerID(id string, el dom.Element)
	unregisterID(id string, el dom.Element)
}

type OverlayRecord struct {
	el     dom.Element
	zIndex int
	order  int
}

// Document is the concrete, exported implementation of Document.
type Document struct {
	lifecycle
	parentNode
	body     dom.Element
	readOnly bool
	byID     map[string]dom.Element

	overlays  []OverlayRecord
	nextOrder int
	modals    []dom.Element

	runtime       Runtime
	activeElement dom.Element
	hasFocus      bool
	selection     *selection
	ranges        rangeRegistry
	mutations     *mutationRegistry // nil while no MutationObserver observes

	// mutating is the reentrancy guard. It is true while an attach or detach
	// walk is executing. Ancestor-mutation inside a lifecycle callback is
	// detected by checking whether the node being mutated is outside the
	// subtree currently being walked.
	mutating           bool
	cachedTextNodes    []TextNodeRecord
	textNodesValid     bool
	lastQueryRoot      dom.Node
	lastQueryTextNodes []TextNodeRecord
	preorderOrders     map[any]NodeOrder
	preorderValid      bool
	visited            map[any]bool
}

// NodeOrder tracks the pre-order traversal boundaries of a node's subtree.
type NodeOrder struct {
	First int
	Last  int
}

type TextNodeRecord struct {
	Node      dom.TextNode
	StartByte int
	EndByte   int
}

// Compile-time assertion.
var _ dom.Document = (*Document)(nil)

// NewDocument creates a connected document with an empty body.
func NewDocument() *Document {
	return NewDocumentWithBody(nil)
}

// NewOrphanDocument creates a shared owner for detached elements. It has no
// owning loop, so dispatch must not reuse document-local scratch space.
func NewOrphanDocument() dom.Document {
	return NewDocument()
}

// Freeze seals a standalone snapshot before publication on the building
// goroutine. Subsequent DOM writes are programming errors.
func (d *Document) Freeze() { d.readOnly = true }

// NewDocumentWithBody adopts a detached port element as the document's body.
func NewDocumentWithBody(body dom.Element) *Document {
	d := newEmptyDocument()
	SetBody(d, body)

	return d
}

func newEmptyDocument() *Document {
	d := &Document{
		byID:    make(map[string]dom.Element),
		visited: make(map[any]bool),
	}
	d.serial = creationOrder.Add(1)
	d.self = d
	d.ownerDocument = d // the document owns itself
	d.connected = true  // the document is always connected
	d.kind = dom.KindDocument
	d.name = "#document"
	d.needsSync = true
	d.selection = newSelection(d)

	return d
}

// CreateElement returns a new, detached Element with the given tag name owned
// by this document.
func (d *Document) CreateElement(tag string) dom.Element {
	return NewElement(d, tag, nil)
}

// CreateTextNode returns a new, detached TextNode with the given data owned
// by this document.
func (d *Document) CreateTextNode(data string) dom.TextNode {
	return NewTextNode(d, data, nil)
}

// HasFocus reports keyboard focus of the presenting host, not a body fallback.
func (d *Document) HasFocus() bool {
	d.assertInTask()

	return d.hasFocus
}

// SetDocumentFocus records the presenting host's input focus on the document loop.
func SetDocumentFocus(doc dom.Document, focused bool) {
	d := doc.(*Document)
	d.assertMutable()
	d.hasFocus = focused
}

// DocumentElement returns the first public element, independently of Body.
func (d *Document) DocumentElement() dom.Element {
	return d.FirstElementChild()
}

// AdoptNode detaches a public subtree and changes ownership in place.
func (d *Document) AdoptNode(node dom.Node) dom.Node {
	d.assertMutable()
	b := asBase(node)
	if b == nil {
		return nil
	}
	b.assertMutable()
	if b.kind == dom.KindDocument || b.inUASubtree {
		return nil
	}

	b.Remove()
	b.adopt(d)

	return b.self
}

// GetElementByID returns the Element whose ID equals id, or nil.
func (d *Document) GetElementByID(id string) dom.Element {
	d.assertInTask()
	return d.byID[id]
}

// Body returns the document's body, independently of overlay and sibling order.
func (d *Document) Body() dom.Element {
	d.assertInTask()
	return d.body
}

// SetBody installs the root supplied by a port during document creation or terminal mount.
func SetBody(doc dom.Document, body dom.Element) {
	d := doc.(*Document)
	if d.body != nil && d.body.Parent() == d {
		d.RemoveChild(d.body)
	}
	if body == nil {
		body = d.CreateElement("body")
	}
	d.body = body
	d.InsertBefore(body, d.FirstChild())
}

func (d *Document) ShowOverlay(el dom.Element, zIndex int) {
	d.assertMutable()
	// If el is already an overlay, update its zIndex.
	for i, o := range d.overlays {
		if o.el == el {
			if o.zIndex == zIndex {
				return
			}
			d.overlays[i].zIndex = zIndex
			d.sortOverlays()
			d.InvalidatePreorderCache()
			d.InvalidateTextNodeCache()
			d.MarkNeedsSync()
			return
		}
	}

	// Add new overlay.
	d.overlays = append(d.overlays, OverlayRecord{
		el:     el,
		zIndex: zIndex,
		order:  d.nextOrder,
	})
	d.nextOrder++
	d.sortOverlays()
	d.InvalidatePreorderCache()
	d.InvalidateTextNodeCache()
	if parent := el.Parent(); parent != nil {
		asBase(parent).MarkNeedsSync()
	}
	d.MarkNeedsSync()
}

func (d *Document) HideOverlay(el dom.Element) {
	d.assertMutable()
	for i, o := range d.overlays {
		if o.el == el {
			d.overlays = collections.DeleteAt(d.overlays, i)
			d.InvalidatePreorderCache()
			d.InvalidateTextNodeCache()
			if parent := el.Parent(); parent != nil {
				asBase(parent).MarkNeedsSync()
			}
			d.MarkNeedsSync()
			return
		}
	}
}

func (d *Document) NumOverlays() int {
	d.assertInTask()
	return len(d.overlays)
}

func (d *Document) OverlayAt(i int) dom.Element {
	d.assertInTask()
	return d.overlays[i].el
}

var emptyOverlaysIter = func(yield func(dom.Element) bool) {}

func (d *Document) Overlays() iter.Seq[dom.Element] {
	d.assertInTask()
	if len(d.overlays) == 0 {
		return emptyOverlaysIter
	}
	return func(yield func(dom.Element) bool) {
		for _, o := range d.overlays {
			if !yield(o.el) {
				return
			}
		}
	}
}

// IsOverlay reports whether el is currently registered in its owner document's top layer.
func IsOverlay(el dom.Element) bool {
	if el == nil {
		return false
	}
	doc, ok := el.OwnerDocument().(*Document)
	if !ok || doc == nil {
		return false
	}
	for _, o := range doc.overlays {
		if o.el == el {
			return true
		}
	}
	return false
}

func (d *Document) ActiveElement() dom.Element {
	d.assertInTask()

	if d.activeElement != nil {
		return d.activeElement
	}

	return d.body
}

func (d *Document) IsElementActive(el dom.Element) bool {
	active := d.ActiveElement()

	return el != nil && el == active
}

func (d *Document) IsElementFocused(el dom.Element) bool {
	focused := d.readFocus()

	return el != nil && el == focused
}

func (d *Document) readFocus() dom.Element {
	d.assertInTask()

	return d.activeElement
}

func (d *Document) recordActive(el dom.Element) {
	d.assertMutable()
	d.activeElement = el
}

func (d *Document) PushScope(scope *dom.FocusScope) {
	d.assertMutable()
	if d.runtime != nil {
		d.runtime.PushScope(scope)
	}
}

func (d *Document) PopScope() {
	d.assertMutable()
	if d.runtime != nil {
		d.runtime.PopScope()
	}
}

func (d *Document) ActiveScope() *dom.FocusScope {
	d.assertInTask()
	if d.runtime == nil {
		return nil
	}

	return d.runtime.ActiveScope()
}

func (d *Document) Mutating() bool {
	d.assertInTask()
	return d.mutating
}

func (d *Document) FocusNext() bool {
	d.assertMutable()

	return d.runtime != nil && d.runtime.FocusNext()
}

func (d *Document) FocusPrev() bool {
	d.assertMutable()

	return d.runtime != nil && d.runtime.FocusPrev()
}

func (d *Document) NavigateFocus(dir dom.Direction) bool {
	d.assertMutable()

	return d.runtime != nil && d.runtime.NavigateFocus(dir)
}

func (d *Document) Selection() dom.Selection {
	d.assertInTask()
	return d.selection
}

// Host returns the target presenting this document, or nil for an unhosted tree.
func (d *Document) Host() dom.Host {
	d.assertInTask()

	if d.runtime == nil {
		return nil
	}

	return d.runtime.Host()
}

// AriaNotify forwards an announcement to the presenting host.
func (d *Document) AriaNotify(announcement string, opts dom.AriaNotifyOptions) {
	d.assertInTask()

	if d.runtime == nil {
		return
	}

	if host := d.runtime.Host(); host != nil {
		host.AriaNotify(announcement, opts)
	}
}

// geometry returns the host's CSSOM View provider, or nil unhosted.
func (d *Document) geometry() Geometry {
	if d.runtime == nil {
		return nil
	}

	return d.runtime.Geometry()
}

// ElementFromPoint returns the topmost public element at the viewport point.
func (d *Document) ElementFromPoint(x, y float32) dom.Element {
	d.assertInTask()

	if g := d.geometry(); g != nil {
		return g.ElementFromPoint(x, y)
	}

	return nil
}

// ElementsFromPoint returns the public elements at the viewport point,
// topmost first.
func (d *Document) ElementsFromPoint(x, y float32) []dom.Element {
	d.assertInTask()

	if g := d.geometry(); g != nil {
		return g.ElementsFromPoint(x, y)
	}

	return nil
}

// CaretPositionFromPoint resolves the caret at the viewport point.
func (d *Document) CaretPositionFromPoint(x, y float32) (dom.CaretPosition, bool) {
	d.assertInTask()

	if g := d.geometry(); g != nil {
		return g.CaretPositionFromPoint(x, y)
	}

	return dom.CaretPosition{}, false
}

// BindHost binds the runtime once before publication and gives its focus
// manager the private writer and reader for stored focus.
func BindHost(doc dom.Document, runtime Runtime) (func(dom.Element), func() dom.Element) {
	d := doc.(*Document)
	if d.runtime != runtime {
		if d.runtime != nil {
			panic("dom: document already has a host")
		}

		d.assertMutable()
		d.runtime = runtime
	}

	return d.recordActive, d.readFocus
}

// CreateRange returns a live range collapsed at the document's start.
func (d *Document) CreateRange() dom.Range {
	origin := boundary{node: d}

	return d.newRange(origin, origin)
}

func (d *Document) sortOverlays() {
	slices.SortFunc(d.overlays, func(a, b OverlayRecord) int {
		if a.zIndex != b.zIndex {
			return a.zIndex - b.zIndex
		}
		return a.order - b.order
	})
}

func (d *Document) InvalidateTextNodeCache() {
	d.assertInTask()
	d.textNodesValid = false
	d.cachedTextNodes = nil
	d.lastQueryRoot = nil
	d.lastQueryTextNodes = nil
}

func (d *Document) InvalidatePreorderCache() {
	d.assertInTask()
	d.preorderValid = false
	d.preorderOrders = nil
}

func (d *Document) PreorderValid() bool {
	d.assertInTask()
	return d.preorderValid
}

func FindNodeAtByteOffset(root dom.Node, targetOffset int) (dom.Node, int) {
	if root == nil {
		return nil, 0
	}
	d, ok := root.OwnerDocument().(*Document)
	if !ok {
		return nil, 0
	}
	if root == d {
		if !d.textNodesValid {
			d.rebuildTextNodes()
		}

		return textAtOffset(d.cachedTextNodes, targetOffset)
	}

	// For sub-roots, cache the text node records of the most recently queried sub-root.
	if d.lastQueryRoot != root || d.lastQueryTextNodes == nil {
		d.lastQueryRoot = root
		var records []TextNodeRecord
		currOffset := 0

		// Do an iterative DFS walk to avoid deep recursion.
		stack := make([]dom.Node, 0, 16)
		stack = append(stack, root)
		clear(d.visited)

		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]

			if n == nil {
				continue
			}

			if d.visited[n] {
				continue
			}
			d.visited[n] = true

			if t, ok := n.(dom.TextNode); ok {
				data := t.Data()
				byteLen := len(data)
				records = append(records, TextNodeRecord{
					Node:      t,
					StartByte: currOffset,
					EndByte:   currOffset + byteLen,
				})
				currOffset += byteLen
			}

			var childNodes []dom.Node
			for child := range LayoutChildren(n) {
				childNodes = append(childNodes, child)
			}
			for _, childNode := range slices.Backward(childNodes) {
				stack = append(stack, childNode)
			}

			if n == d {
				var overlayNodes []dom.Element
				for el := range d.Overlays() {
					overlayNodes = append(overlayNodes, el)
				}
				for _, overlayNode := range slices.Backward(overlayNodes) {
					stack = append(stack, overlayNode)
				}
			}
		}

		d.lastQueryTextNodes = records
	}

	// Perform binary search on the cached sub-root text nodes
	return textAtOffset(d.lastQueryTextNodes, targetOffset)
}

func (d *Document) computePreorderIndices() {
	d.preorderOrders = make(map[any]NodeOrder)
	d.preorderValid = true
	count := 0
	clear(d.visited)
	var walk func(dom.Node) int
	walk = func(n dom.Node) int {
		if n == nil {
			return count
		}
		identity := n

		if d.visited[identity] {
			return count
		}
		d.visited[identity] = true

		if _, ok := d.preorderOrders[identity]; !ok {
			first := count
			count++
			d.preorderOrders[identity] = NodeOrder{First: first, Last: first}
		}

		for child := range LayoutChildren(n) {
			walk(child)
		}
		if n == d {
			for el := range d.Overlays() {
				walk(el)
			}
		}

		last := count - 1
		o := d.preorderOrders[identity]
		o.Last = last
		d.preorderOrders[identity] = o

		return count
	}
	walk(d)
}

func (d *Document) PreorderOrders() map[any]NodeOrder {
	d.assertInTask()
	if !d.preorderValid {
		d.computePreorderIndices()
	}
	return d.preorderOrders
}

// Identity returns the created node, even within a control's private tree.
func Identity(n dom.Node) dom.Node {
	if b := asBase(n); b != nil {
		return b.self
	}

	return n
}

// --- attach / detach walks --------------------------------------------------

func (d *Document) attachWalk(parent dom.Node, child dom.Node) {
	parentConnected := parent.IsConnected()
	d.walkAttach(child, parentConnected)
}

func (d *Document) walkAttach(n dom.Node, parentConnected bool) {
	b := asBase(n)
	if b == nil || !parentConnected || b.connected {
		return
	}

	b.connected = true
	d.registerNode(n)
	if lc, ok := n.(dom.Lifecycle); ok {
		lc.OnConnected()
	}

	for child := range n.ChildNodes() {
		d.walkAttach(child, b.connected)
	}
}

func (d *Document) detachWalk(parent dom.Node, child dom.Node) {
	parentConnected := parent.IsConnected()
	if b := asBase(child); parentConnected && b != nil && b.connected && d.runtime != nil {
		d.runtime.PointerCaptureLeaving(child)
	}

	d.walkDetach(child, parentConnected)
}

func (d *Document) walkDetach(n dom.Node, parentConnected bool) {
	b := asBase(n)
	if b == nil || !parentConnected || !b.connected {
		return
	}

	// Recurse into children first (post-order: children before parent).
	for child := range n.ChildNodes() {
		d.walkDetach(child, true)
	}

	if active := d.activeElement; active != nil && (active == n || isDescendantOf(active, n)) {
		d.runtime.FocusLeaving(n)
	}

	// Step 1: lifecycle callback fires while IsConnected() is still true.
	if lc, ok := n.(dom.Lifecycle); ok {
		lc.OnDisconnected()
	}
	for child := range n.ChildNodes() {
		d.walkDetach(child, true)
	}
	// Step 2: unregister then flip connected flag.
	d.unregisterNode(n)
	b.connected = false
	if el, ok := AsDirtyElement(n).(*Element); ok && el != nil {
		el.hovered = false
		el.active = false
	}
}

func isDescendantOf(child, ancestor dom.Node) bool {
	for cur := child.Parent(); cur != nil; cur = cur.Parent() {
		if cur == ancestor {
			return true
		}
	}
	return false
}

// --- registry helpers -------------------------------------------------------

func (d *Document) registerNode(n dom.Node) {
	if el, ok := n.(dom.Element); ok {
		if id := el.ID(); id != "" {
			// Identity registry uses the current self pointer.
			d.byID[id] = el
		}
	}
}

func (d *Document) unregisterNode(n dom.Node) {
	if el, ok := n.(dom.Element); ok {
		d.unregisterID(el.ID(), el)
	}
}

func (d *Document) registerID(id string, el dom.Element) {
	if id != "" {
		d.byID[id] = el
	}
}

// unregisterID removes the index entry for id only when it still belongs to
// el. A node that replaced el under the same id keeps its registration.
func (d *Document) unregisterID(id string, el dom.Element) {
	if id == "" {
		return
	}
	cur, ok := d.byID[id]
	if !ok {
		return
	}
	if cur != el {
		b := asBase(cur)
		if b == nil || b != asBase(el) {
			return
		}
	}
	delete(d.byID, id)
}

func (d *Document) asBase() *BaseNode { return &d.BaseNode }

func (d *Document) rebuildTextNodes() {
	// Build the cache
	var records []TextNodeRecord
	currOffset := 0
	clear(d.visited)
	var walkBuild func(dom.Node)
	walkBuild = func(n dom.Node) {
		if n == nil {
			return
		}
		if d.visited[n] {
			return
		}
		d.visited[n] = true

		if t, ok := n.(dom.TextNode); ok {
			data := t.Data()
			byteLen := len(data)
			records = append(records, TextNodeRecord{
				Node:      t,
				StartByte: currOffset,
				EndByte:   currOffset + byteLen,
			})
			currOffset += byteLen
		}
		for child := range LayoutChildren(n) {
			walkBuild(child)
		}
		if n == d {
			for el := range d.Overlays() {
				walkBuild(el)
			}
		}
	}
	walkBuild(d)
	d.cachedTextNodes = records
	d.textNodesValid = true
}

func textAtOffset(records []TextNodeRecord, targetOffset int) (dom.Node, int) {
	n := len(records)
	low, high := 0, n-1
	var foundRecord *TextNodeRecord
	for low <= high {
		mid := (low + high) / 2
		rec := &records[mid]
		if targetOffset < rec.StartByte {
			high = mid - 1
		} else if targetOffset > rec.EndByte {
			low = mid + 1
		} else {
			foundRecord = rec

			break
		}
	}

	if foundRecord != nil {
		t := foundRecord.Node
		data := t.Data()
		remaining := targetOffset - foundRecord.StartByte
		runeOffset := 0
		byteCount := 0
		for _, r := range data {
			if byteCount >= remaining {
				break
			}
			byteCount += utf8.RuneLen(r)
			runeOffset++
		}

		return t, runeOffset
	}

	// Fallback to the end of the last TextNode in the subtree
	if len(records) > 0 {
		lastRec := &records[len(records)-1]
		t := lastRec.Node

		return t, utf8.RuneCountInString(t.Data())
	}

	return nil, 0
}
