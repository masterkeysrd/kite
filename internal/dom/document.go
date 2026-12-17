package dom

import (
	"context"
	"iter"
	"slices"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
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

// ScrollSteps queues scroll notifications for a rendering update.
type ScrollSteps interface {
	QueueScroll(func())
}

type callbackScope interface {
	// AssertInTask rejects calls from any goroutine during idle periods in kitestrict builds.
	AssertInTask()
	// InvokeListener runs a listener on the document loop and checkpoints its microtasks.
	InvokeListener(event.Listener, event.Event)
}

// DispatcherFor returns the owning dispatcher or a standalone dispatcher.
func DispatcherFor(doc dom.Document) *event.Dispatcher {
	if d, ok := doc.(*Document); ok && d != nil && d.Dispatcher != nil {
		return d.Dispatcher
	}
	return event.NewDispatcher()
}

// Document is the concrete, exported implementation of Document.
type Document struct {
	lifecycle
	BaseNode
	body     dom.Element
	readOnly bool
	byID     map[string]dom.Element

	overlays  []OverlayRecord
	nextOrder int

	focusHandle FocusHandle
	host        any
	layout      dom.Layout

	// ScrollSteps queues notifications for the document's next rendering update.
	ScrollSteps ScrollSteps
	// Callbacks invokes listeners in the owning document's callback scope.
	Callbacks callbackScope
	// OwnerLoop is fixed before publication. Cross-window setters need the
	// queue even when this document is idle and DOM reads are forbidden.
	OwnerLoop dom.Loop
	// Dispatcher routes events along paths in this document.
	Dispatcher *event.Dispatcher

	selection *Selection

	selectionDragging bool
	anchorNode        dom.Node
	anchorOffset      int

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

// Freeze seals a standalone snapshot before publication on the building
// goroutine. Subsequent DOM writes are programming errors.
func (d *Document) Freeze() { d.readOnly = true }

// NewDocumentWithBody adopts a detached port element as the document's body.
func NewDocumentWithBody(body dom.Element) *Document {
	d := &Document{
		byID: make(map[string]dom.Element),

		visited: make(map[any]bool),
	}
	d.self = d
	d.ownerDocument = d // the document owns itself
	d.connected = true  // the document is always connected
	d.kind = dom.KindDocument
	d.name = "#document"
	d.needsSync = true
	d.selection = newSelection(d)
	SetBody(d, body)

	d.AddEventListener(event.EventMouseDown, d.handleMouseDown)
	d.AddEventListener(event.EventMouseMove, d.handleMouseMove)
	d.AddEventListener(event.EventMouseUp, d.handleMouseUp)
	d.AddEventListener(event.EventCopy, d.handleCopy)
	d.AddEventListener(event.EventCut, d.handleCopy) // Cut also copies to clipboard

	return d
}

// CreateElement returns a new, detached Element with the given tag name owned
// by this document.
func (d *Document) CreateElement(tag string, self dom.Node) dom.Element {
	d.assertMutable()
	return newElement(tag, d, self)
}

// CreateTextNode returns a new, detached TextNode with the given data owned
// by this document.
func (d *Document) CreateTextNode(data string, self dom.Node) dom.TextNode {
	d.assertMutable()
	return newTextNode(data, d, self)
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
		body = d.CreateElement("body", nil)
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

func (d *Document) Focus(el dom.Element) {
	d.assertMutable()
	if d.focusHandle != nil {
		d.focusHandle.Focus(el)
	}
}

func (d *Document) IsFocused(el dom.Element) bool {
	d.assertInTask()
	if d.focusHandle != nil {
		return d.focusHandle.IsFocused(el)
	}
	return false
}

func (d *Document) PushScope(scope *dom.FocusScope) {
	d.assertMutable()
	if d.focusHandle != nil {
		d.focusHandle.PushScope(scope)
	}
}

func (d *Document) PopScope() {
	d.assertMutable()
	if d.focusHandle != nil {
		d.focusHandle.PopScope()
	}
}

func (d *Document) ActiveScope() *dom.FocusScope {
	d.assertInTask()
	if d.focusHandle != nil {
		return d.focusHandle.ActiveScope()
	}
	return nil
}

func (d *Document) Mutating() bool {
	d.assertInTask()
	return d.mutating
}

func (d *Document) CurrentFocus() dom.Element {
	d.assertInTask()
	if d.focusHandle != nil {
		return d.focusHandle.Current()
	}
	return nil
}

func (d *Document) NextFocus() bool {
	d.assertMutable()
	if d.focusHandle != nil {
		return d.focusHandle.Next()
	}
	return false
}

func (d *Document) PreviousFocus() bool {
	d.assertMutable()
	if d.focusHandle != nil {
		return d.focusHandle.Previous()
	}
	return false
}

func (d *Document) NavigateFocus(dir dom.Direction) bool {
	d.assertMutable()
	if d.focusHandle != nil {
		return d.focusHandle.NavigateFocus(dir)
	}
	return false
}

func (d *Document) MoveCaret(dir dom.Direction) bool {
	d.assertMutable()
	if d.focusHandle != nil {
		return d.focusHandle.MoveCaret(dir)
	}
	return false
}

func SetFocusHandle(doc dom.Document, handle FocusHandle) {
	if d, ok := doc.(*Document); ok {
		d.focusHandle = handle
	}
}

func (d *Document) Selection() dom.Selection {
	d.assertInTask()
	return d.selection
}

func (d *Document) clipboard() (context.Context, clipboard.Clipboard) {
	ctx := context.Background()
	if host, ok := dom.HostAs[interface {
		// Clipboard returns the document loop's clipboard provider.
		Clipboard() clipboard.Clipboard
		// Scheduler returns the loop for clipboard notifications.
		Scheduler() scheduler.Scheduler
	}](d); ok {
		return scheduler.WithTask(ctx, host.Scheduler()), host.Clipboard()
	}
	return ctx, nil
}

// Loop returns the immutable scheduling link without entering DOM task scope.
func (d *Document) Loop() dom.Loop { return d.OwnerLoop }

func (d *Document) Host() any {
	d.assertInTask()
	return d.host
}
func (d *Document) SetHost(host any) {
	d.assertMutable()
	d.host = host
}

// Layout returns the engine's geometry queries on the document loop.
func (d *Document) Layout() dom.Layout {
	d.assertInTask()
	return d.layout
}

// SetLayout installs the host's geometry provider during document setup.
func (d *Document) SetLayout(layout dom.Layout) {
	d.assertMutable()
	d.layout = layout
}

func (d *Document) CreateRange() dom.Range {
	d.assertMutable()
	return &Range{doc: d}
}

func (d *Document) sortOverlays() {
	slices.SortFunc(d.overlays, func(a, b OverlayRecord) int {
		if a.zIndex != b.zIndex {
			return a.zIndex - b.zIndex
		}
		return a.order - b.order
	})
}

// --- Mouse Handlers ---------------------------------------------------------

func hasDisabledAncestor(target event.EventTarget) bool {
	node, ok := target.(dom.Node)
	if !ok {
		return false
	}

	for cur := node; cur != nil; cur = cur.Parent() {
		if dis, ok := Outer(cur).(dom.Disableable); ok && dis.IsDisabled() {
			return true
		}
	}
	return false
}

func (d *Document) finishSelectionDrag() {
	d.selectionDragging = false

	if d.selection.RangeCount() > 0 {
		rng := d.selection.GetRangeAt(0)
		if rng.IsCollapsed() {
			d.selection.RemoveAllRanges()
		}
	}
}

func clampRangeOffset(n dom.Node, offset int) int {
	if offset < 0 {
		return 0
	}
	if t, ok := n.(dom.TextNode); ok {
		return min(offset, utf8.RuneCountInString(t.Data()))
	}
	count := 0
	for range LayoutChildren(n) {
		count++
	}
	return min(offset, count)
}

func (d *Document) handleMouseDown(ev event.Event) {
	if ev.DefaultPrevented() {
		d.selectionDragging = false
		return
	}

	mev, ok := ev.(*event.MouseEvent)
	if !ok || mev.Button != event.ButtonLeft {
		return
	}

	if hasDisabledAncestor(ev.OriginalTarget()) {
		d.selectionDragging = false
		d.selection.RemoveAllRanges()
		return
	}

	hitTest, ok := d.layout.(interface {
		NodeAtPoint(x, y float32) (dom.Node, int)
	})
	if !ok {
		return
	}

	node, runeOffset := hitTest.NodeAtPoint(mev.Screen.X, mev.Screen.Y)
	if node == nil || node.OwnerDocument() != d || !node.IsConnected() {
		d.selectionDragging = false
		d.selection.RemoveAllRanges()
		return
	}
	runeOffset = clampRangeOffset(node, runeOffset)

	d.anchorNode = node
	d.anchorOffset = runeOffset
	d.selectionDragging = true

	// Clear existing selection and create a new collapsed range.
	d.selection.RemoveAllRanges()
	rng := d.CreateRange()
	rng.SetStart(node, runeOffset)
	rng.Collapse(true)
	d.selection.AddRange(rng)
}

func (d *Document) handleMouseMove(ev event.Event) {
	if !d.selectionDragging {
		return
	}

	mev, ok := ev.(*event.MouseEvent)
	if !ok {
		return
	}

	if mev.Button != event.ButtonLeft {
		d.finishSelectionDrag()
		return
	}

	if d.anchorNode == nil || d.anchorNode.OwnerDocument() != d || !d.anchorNode.IsConnected() {
		d.finishSelectionDrag()
		return
	}

	hitTest, ok := d.layout.(interface {
		NodeAtPoint(x, y float32) (dom.Node, int)
	})
	if !ok {
		return
	}

	currNode, currRuneOffset := hitTest.NodeAtPoint(mev.Screen.X, mev.Screen.Y)
	if currNode == nil || currNode.OwnerDocument() != d || !currNode.IsConnected() {
		return
	}

	d.anchorOffset = clampRangeOffset(d.anchorNode, d.anchorOffset)
	currRuneOffset = clampRangeOffset(currNode, currRuneOffset)

	// Update the selection range.
	if d.selection.RangeCount() > 0 {
		rng := d.selection.GetRangeAt(0)
		cmp := d.comparePositions(d.anchorNode, d.anchorOffset, currNode, currRuneOffset)
		if cmp <= 0 {
			rng.SetStart(d.anchorNode, d.anchorOffset)
			rng.SetEnd(currNode, currRuneOffset)
		} else {
			rng.SetStart(currNode, currRuneOffset)
			rng.SetEnd(d.anchorNode, d.anchorOffset)
		}
	}
}

func (d *Document) handleMouseUp(ev event.Event) {
	if !d.selectionDragging {
		return
	}
	d.finishSelectionDrag()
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
			// Build the cache
			var records []TextNodeRecord
			currOffset := 0
			clear(d.visited)
			var walkBuild func(dom.Node)
			walkBuild = func(n dom.Node) {
				if n == nil {
					return
				}
				identity := n
				curr := n
				for {
					if u := Unwrap(curr); u != nil && u != curr {
						curr = u
						identity = u
						continue
					}
					break
				}
				if d.visited[identity] {
					return
				}
				d.visited[identity] = true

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

		// Perform binary search on d.cachedTextNodes
		n := len(d.cachedTextNodes)
		if n > 0 {
			low, high := 0, n-1
			var foundRecord *TextNodeRecord
			for low <= high {
				mid := (low + high) / 2
				rec := &d.cachedTextNodes[mid]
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
		}

		// Fallback to the end of the last TextNode in the subtree
		if len(d.cachedTextNodes) > 0 {
			lastRec := &d.cachedTextNodes[len(d.cachedTextNodes)-1]
			t := lastRec.Node
			return t, utf8.RuneCountInString(t.Data())
		}
		return nil, 0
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

			identity := n
			curr := n
			for {
				if u := Unwrap(curr); u != nil && u != curr {
					curr = u
					identity = u
					continue
				}
				break
			}
			if d.visited[identity] {
				continue
			}
			d.visited[identity] = true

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
	n := len(d.lastQueryTextNodes)
	if n > 0 {
		low, high := 0, n-1
		var foundRecord *TextNodeRecord
		for low <= high {
			mid := (low + high) / 2
			rec := &d.lastQueryTextNodes[mid]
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
	}

	// Fallback to the end of the last TextNode in the subtree
	if len(d.lastQueryTextNodes) > 0 {
		lastRec := &d.lastQueryTextNodes[len(d.lastQueryTextNodes)-1]
		t := lastRec.Node
		return t, utf8.RuneCountInString(t.Data())
	}
	return nil, 0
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
		// Unwrap node to canonical base to support wrapping
		identity := n
		curr := n
		for {
			if u := Unwrap(curr); u != nil && u != curr {
				curr = u
				identity = u
				continue
			}
			break
		}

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

func (d *Document) comparePositions(nodeA dom.Node, offsetA int, nodeB dom.Node, offsetB int) int {
	if nodeA == nodeB {
		return offsetA - offsetB
	}

	// Unwrap nodes to get canonical pointers for comparison.
	unwrap := func(n dom.Node) dom.Node {
		curr := n
		for {
			if u := Unwrap(curr); u != nil && u != curr {
				curr = u
				continue
			}
			break
		}
		return curr
	}
	uA := unwrap(nodeA)
	uB := unwrap(nodeB)
	if uA == uB {
		return offsetA - offsetB
	}

	if !d.preorderValid {
		d.computePreorderIndices()
	}

	ordA, okA := d.preorderOrders[uA]
	ordB, okB := d.preorderOrders[uB]
	if okA && okB {
		return ordA.First - ordB.First
	}

	// Fallback in case either node is not in the cache (e.g. detached nodes).
	var first dom.Node
	var walk func(dom.Node) bool
	walk = func(n dom.Node) bool {
		unwrapped := unwrap(n)
		if unwrapped == uA {
			first = nodeA
			return false
		}
		if unwrapped == uB {
			first = nodeB
			return false
		}
		for child := range LayoutChildren(n) {
			if !walk(child) {
				return false
			}
		}
		if n == d {
			for el := range d.Overlays() {
				if !walk(el) {
					return false
				}
			}
		}
		return true
	}
	walk(d)

	if first == nodeA {
		return -1
	}
	return 1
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

	// If this node is (or contains) the currently focused element, automatically
	// traverse up the parent tree to find the nearest focusable ancestor that is NOT
	// being unmounted. If none exists, clear focus (which falls back to root element).
	if d.focusHandle != nil {
		focused := d.focusHandle.Current()
		if focused != nil && (focused == n || isDescendantOf(focused, n)) {
			var fallback dom.Element
			for cur := n.Parent(); cur != nil; cur = cur.Parent() {
				if el, ok := cur.(dom.Element); ok && el.TabIndex() >= 0 {
					if raw, ok := el.(*Element); ok && raw.outer != nil {
						if outerEl, ok := raw.outer.(dom.Element); ok {
							fallback = outerEl
							break
						}
					}
					fallback = el
					break
				}
			}
			d.focusHandle.Focus(fallback)
		}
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

// --- Clipboard Handlers -----------------------------------------------------

func (d *Document) handleCopy(ev event.Event) {
	ce, ok := ev.(*event.ClipboardEvent)
	if !ok {
		return
	}

	// If the event doesn't already have text (e.g. from a focused element's
	// local selection), use the global document selection.
	if _, hasText := ce.Items[event.MimeTextPlain]; !hasText {
		if text := d.selection.String(); text != "" {
			ce.Items[event.MimeTextPlain] = []byte(text)
		}
	}

	// Synchronize to the system clipboard if a provider is available.
	if ctx, cb := d.clipboard(); cb != nil {
		if text := ce.Text(); text != "" {
			cb.WriteText(ctx, text)
		}
	}
}

func (d *Document) handlePaste(ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	ce, ok := ev.(*event.ClipboardEvent)
	if !ok {
		return
	}

	// If the items map is empty (e.g. a raw Ctrl+V that hasn't been handled
	// by a terminal extension), populate from system clipboard provider.
	if len(ce.Items) != 0 {
		return
	}

	if ctx, cb := d.clipboard(); cb != nil {
		cb.ReadText(ctx).Then(func(text string) {
			if text != "" {
				// Re-dispatch a new paste event with the retrieved text.
				// This ensures that listeners get the data they were expecting.
				newEv := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
				newEv.SetText(text)
				DispatcherFor(d).Dispatch(newEv, []event.EventTarget{d})
			}
		}, func(err error) {
			// Ignore errors for now.
		})
	}
}

// FocusHandle is the interface for the focus management implementation injected
// by the engine. It decouples the logical DOM from the focus package.
type FocusHandle interface {
	Focus(el dom.Element)
	IsFocused(el dom.Element) bool
	PushScope(scope *dom.FocusScope)
	PopScope()
	ActiveScope() *dom.FocusScope
	Current() dom.Element
	Next() bool
	Previous() bool

	NavigateFocus(dir dom.Direction) bool
	MoveCaret(dir dom.Direction) bool
}
