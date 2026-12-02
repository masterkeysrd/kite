package dom

import (
	"iter"
	"slices"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/internal/collections"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/terminal"
)

// idRegistrar is an unexported interface implemented by *Document.
// Element uses it (via a type assertion on ownerDocument) to maintain
// the O(1) ID map without creating an import cycle or exposing internals.
type idRegistrar interface {
	registerID(id string, el dom.Element)
	unregisterID(id string)
}

type OverlayRecord struct {
	el     dom.Element
	zIndex int
	order  int
}

// Document is the concrete, exported implementation of Document.
type Document struct {
	BaseNode
	byID    map[string]dom.Element
	anchors map[string]dom.Element

	overlays  []OverlayRecord
	nextOrder int

	focusHandle dom.FocusHandle
	terminal    terminal.Terminal
	defaultView dom.View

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
	preorderOrders     map[any]render.NodeOrder
	preorderValid      bool
	visited            map[any]bool
}

type TextNodeRecord struct {
	Node      dom.TextNode
	StartByte int
	EndByte   int
}

// Compile-time assertion.
var _ dom.Document = (*Document)(nil)

// NewDocument creates and returns a new, empty Document.
// The document itself is always connected.
func NewDocument() *Document {
	d := &Document{
		byID:    make(map[string]dom.Element),
		anchors: make(map[string]dom.Element),
		visited: make(map[any]bool),
	}
	d.self = d
	d.ownerDocument = d // the document owns itself
	d.connected = true  // the document is always connected
	d.kind = dom.KindDocument
	d.name = "#document"
	d.needsSync = true
	d.selection = newSelection(d)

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
	return newElement(tag, d, self)
}

// CreateTextNode returns a new, detached TextNode with the given data owned
// by this document.
func (d *Document) CreateTextNode(data string, self dom.Node) dom.TextNode {
	return newTextNode(data, d, self)
}

// GetElementByID returns the Element whose ID equals id, or nil.
func (d *Document) GetElementByID(id string) dom.Element {
	return d.byID[id]
}

// FindAnchor returns the Element registered under name in the anchor registry,
// or nil.
func (d *Document) FindAnchor(name string) dom.Element {
	return d.anchors[name]
}

// RegisterAnchor adds el to the anchor registry under name.
func (d *Document) RegisterAnchor(name string, el dom.Element) {
	if name != "" {
		d.anchors[name] = el
	}
}

// UnregisterAnchor removes the entry for name from the anchor registry.
func (d *Document) UnregisterAnchor(name string) {
	delete(d.anchors, name)
}

func (d *Document) Body() dom.Element {
	for child := range d.ChildNodes() {
		if el, ok := child.(dom.Element); ok {
			return el
		}
	}
	return nil
}

func (d *Document) ShowOverlay(el dom.Element, zIndex int) {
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
	return len(d.overlays)
}

var emptyOverlaysIter = func(yield func(dom.Element) bool) {}

func (d *Document) Overlays() iter.Seq[dom.Element] {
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
	if d.focusHandle != nil {
		d.focusHandle.Focus(el)
	}
}

func (d *Document) IsFocused(el dom.Element) bool {
	if d.focusHandle != nil {
		return d.focusHandle.IsFocused(el)
	}
	return false
}

func (d *Document) PushScope(scope *dom.FocusScope) {
	if d.focusHandle != nil {
		d.focusHandle.PushScope(scope)
	}
}

func (d *Document) PopScope() {
	if d.focusHandle != nil {
		d.focusHandle.PopScope()
	}
}

func (d *Document) ActiveScope() *dom.FocusScope {
	if d.focusHandle != nil {
		return d.focusHandle.ActiveScope()
	}
	return nil
}

func (d *Document) Mutating() bool {
	return d.mutating
}

func (d *Document) CurrentFocus() dom.Element {
	if d.focusHandle != nil {
		return d.focusHandle.Current()
	}
	return nil
}

func (d *Document) NextFocus() bool {
	if d.focusHandle != nil {
		return d.focusHandle.Next()
	}
	return false
}

func (d *Document) PreviousFocus() bool {
	if d.focusHandle != nil {
		return d.focusHandle.Previous()
	}
	return false
}

func (d *Document) NavigateFocus(dir dom.Direction) bool {
	if d.focusHandle != nil {
		return d.focusHandle.NavigateFocus(dir)
	}
	return false
}

func (d *Document) MoveCaret(dir dom.Direction) bool {
	if d.focusHandle != nil {
		return d.focusHandle.MoveCaret(dir)
	}
	return false
}

func (d *Document) SetFocusHandle(handle dom.FocusHandle) {
	d.focusHandle = handle
}

func (d *Document) Selection() dom.Selection {
	return d.selection
}

func (d *Document) clipboard() terminal.Clipboard {
	if d.terminal == nil {
		return nil
	}

	return d.terminal.Clipboard()
}

// Terminal returns the host environment, or nil if none is attached.
func (d *Document) Terminal() terminal.Terminal {
	return d.terminal
}

// SetTerminal attaches the host environment to the document.
func (d *Document) SetTerminal(t terminal.Terminal) {
	d.terminal = t
}

func (d *Document) DefaultView() dom.View     { return d.defaultView }
func (d *Document) SetDefaultView(v dom.View) { d.defaultView = v }

func (d *Document) CreateRange() dom.Range {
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

	if d.defaultView == nil {
		return
	}

	node, runeOffset := d.defaultView.NodeAtPoint(mev.Screen.X, mev.Screen.Y)
	if node == nil {
		d.selectionDragging = false
		d.selection.RemoveAllRanges()
		return
	}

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

	if d.defaultView == nil {
		return
	}

	currNode, currRuneOffset := d.defaultView.NodeAtPoint(mev.Screen.X, mev.Screen.Y)
	if currNode == nil {
		return
	}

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
	d.textNodesValid = false
	d.cachedTextNodes = nil
	d.lastQueryRoot = nil
	d.lastQueryTextNodes = nil
}

func (d *Document) InvalidatePreorderCache() {
	d.preorderValid = false
	d.preorderOrders = nil
}

func (d *Document) PreorderValid() bool {
	return d.preorderValid
}

func (d *Document) FindNodeAtByteOffset(root dom.Node, targetOffset int) (dom.Node, int) {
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
					if u := curr.Unwrap(); u != nil && u != curr {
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
				if u := curr.Unwrap(); u != nil && u != curr {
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
	d.preorderOrders = make(map[any]render.NodeOrder)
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
			if u := curr.Unwrap(); u != nil && u != curr {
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

		first := count
		if _, ok := d.preorderOrders[identity]; !ok {
			count++
			d.preorderOrders[identity] = render.NodeOrder{First: first, Last: first}
		} else {
			first = d.preorderOrders[identity].First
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

func (d *Document) PreorderOrders() map[any]render.NodeOrder {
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
			if u := curr.Unwrap(); u != nil && u != curr {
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
	if b == nil {
		return
	}

	// Steps 2 & 3: connection + registry + lifecycle.
	if parentConnected {
		b.connected = true
		d.registerNode(n)
		if lc, ok := n.(dom.Lifecycle); ok {
			lc.OnConnected()
		}
	}

	// Recurse into children (pre-order: parent handled before children).
	for child := range n.ChildNodes() {
		d.walkAttach(child, parentConnected)
	}
}

func (d *Document) detachWalk(parent dom.Node, child dom.Node) {
	parentConnected := parent.IsConnected()
	d.walkDetach(child, parentConnected)
}

func (d *Document) walkDetach(n dom.Node, parentConnected bool) {
	b := asBase(n)
	if b == nil {
		return
	}

	// Recurse into children first (post-order: children before parent).
	for child := range n.ChildNodes() {
		d.walkDetach(child, parentConnected)
	}

	if parentConnected {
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
		// Step 2: unregister then flip connected flag.
		d.unregisterNode(n)
		b.connected = false
		if el, ok := AsDirtyElement(n).(*Element); ok && el != nil {
			el.hovered = false
			el.active = false
		}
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
		if id := el.ID(); id != "" {
			delete(d.byID, id)
		}
	}
}

func (d *Document) registerID(id string, el dom.Element) {
	if id != "" {
		d.byID[id] = el
	}
}

func (d *Document) unregisterID(id string) {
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
	if cb := d.clipboard(); cb != nil {
		if text := ce.Text(); text != "" {
			cb.WriteText(text)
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

	if cb := d.clipboard(); cb != nil {
		cb.ReadText().Then(func(text string) {
			if text != "" {
				// Re-dispatch a new paste event with the retrieved text.
				// This ensures that listeners get the data they were expecting.
				newEv := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
				newEv.SetText(text)
				d.DispatchToTarget(newEv)
			}
		}, func(err error) {
			// Ignore errors for now.
		})
	}
}
