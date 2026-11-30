package element

// TextControlBase is a generic base struct shared by InputElement and
// TextAreaElement. It centralises terminal coordinate math, scroll-cursor
// tracking, and default event handling so that fixes need only be applied
// once.
//
// Constraints:
//  1. TextControlBase does not know about the UA shadow subtree structure;
//     it only knows about a single "ContentElement" element which holds the IFC line boxes.
//  2. It relies on the host element's Scroll/ScrollTo methods for actual
//     scroll state, as mandated by ADR-012. It must never call txa.Scroll/
//     ScrollTo DOM methods. TextControlBase MUST NOT store scrollX/Y fields.
//  3. syncCallback MUST be called after any buffer mutation so that the
//     concrete element can rebuild its UA subtree and mark the render tree dirty.

import (
	"image/color"

	"github.com/masterkeysrd/kite/cursor"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/text"
	"github.com/masterkeysrd/kite/key"
	"github.com/masterkeysrd/kite/style"
)

type TextControlBase[T Element] struct {
	host           T
	ContentElement dom.Element
	buf            *text.Buffer
	isMultiline    bool
	syncCallback   func()

	// lastKnownCX/Y track the caret position in content-box coordinates at the
	// time of the last layout.
	lastKnownCX int
	lastKnownCY int

	// needsScrollIntoView is a flag set after a mutation or cursor move;
	// it triggers a ScrollCursorIntoView call during the commit/paint phase.
	needsScrollIntoView bool

	// lastSyncedOffset tracks the buffer offset at the time lastKnownCX/Y
	// were computed.
	lastSyncedOffset int

	// selectionStart and selectionEnd track the current local selection in
	// byte offsets. If selectionStart == selectionEnd, there is no selection.
	selectionStart int
	selectionEnd   int

	// lastNotifiedSelStart and lastNotifiedSelEnd track the last (selectionStart,
	// selectionEnd) offsets dispatched via EventSelectionChange on b.host.
	lastNotifiedSelStart int
	lastNotifiedSelEnd   int

	// isDragging is true during a mouse selection drag.
	isDragging bool

	// mouseMoveSub and mouseUpSub track the global document listeners during
	// a drag operation.
	mouseMoveSub event.Subscription
	mouseUpSub   event.Subscription

	// lastSyncedVersion tracks the buffer.Version() at the time of the last
	// full shadow-DOM rebuild.
	lastSyncedVersion int64

	// lastRenderedVersion tracks the buffer.Version() at the time of the last
	// paint phase.
	lastRenderedVersion int64

	// lastKnownBounds tracks the layout bounding box of the text control to detect
	// position and size changes (such as when a sidebar collapses/expands).
	lastKnownBounds geom.Rect

	// onChange is invoked on user-initiated buffer edits (never programmatic SetValue).
	onChange func(string)

	toDisplayOffsetFn   func(int) int
	fromDisplayOffsetFn func(int) int
	isMaskedFn          func() bool
}

func (b *TextControlBase[T]) bufferToDisplayOffset(offset int) int {
	if b.toDisplayOffsetFn != nil {
		return b.toDisplayOffsetFn(offset)
	}
	return offset
}

func (b *TextControlBase[T]) displayToBufferOffset(offset int) int {
	if b.fromDisplayOffsetFn != nil {
		return b.fromDisplayOffsetFn(offset)
	}
	return offset
}

func (b *TextControlBase[T]) isMasked() bool {
	return b.isMaskedFn != nil && b.isMaskedFn()
}

func (b *TextControlBase[T]) emitInput() {
	val := b.buf.Value()
	if b.onChange != nil {
		b.onChange(val)
	}
	b.host.DispatchEvent(event.NewInput(val))
}

// InitTextControlBase initialises the base with its dependencies.
// host is the outer dom.Element (the shadow host for the control).
// ContentElement is the inner block element whose IFC children form the text layout.
// buf is the editor buffer.
// isMultiline distinguishes textarea (true) from input (false).
// sync is the concrete element's sync callback.
func (b *TextControlBase[T]) InitTextControlBase(
	host T,
	ContentElement dom.Element,
	buf *text.Buffer,
	isMultiline bool,
	sync func(),
) {
	b.host = host
	b.ContentElement = ContentElement
	b.buf = buf
	b.isMultiline = isMultiline
	b.syncCallback = sync
	b.lastSyncedVersion = -1   // force first sync
	b.lastRenderedVersion = -1 // force first paint
	b.lastSyncedOffset = -1    // force first cursor calc
	b.selectionStart = buf.ByteOffset()
	b.selectionEnd = buf.ByteOffset()
	b.lastNotifiedSelStart = b.selectionStart
	b.lastNotifiedSelEnd = b.selectionEnd
}

// WireTextControlEvents wires up default key bindings and mouse events.
func (b *TextControlBase[T]) WireTextControlEvents() {
	b.host.AddEventListener(event.EventMouseDown, b.handleMouseDown)
	b.host.AddEventListener(event.EventKeyDown, b.handleKeyDown)
	b.host.AddEventListener(event.EventCopy, b.handleCopy)
	b.host.AddEventListener(event.EventCut, b.handleCut)
}

// HandleDefaultAction performs post-dispatch default actions for the text
// control (e.g., inserting pasted text) unless a listener called PreventDefault().
func (b *TextControlBase[T]) HandleDefaultAction(ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	if ev.Type() == event.EventPaste {
		b.handlePaste(ev)
	}
}

// SetSelectionRange sets the selection to the given byte offsets.
// It moves the cursor to end and triggers a sync.
func (b *TextControlBase[T]) SetSelectionRange(start, end int) {
	maxLen := len(b.buf.Value())
	if start < 0 {
		start = 0
	}
	if start > maxLen {
		start = maxLen
	}
	if end < 0 {
		end = 0
	}
	if end > maxLen {
		end = maxLen
	}

	b.selectionStart = start
	b.selectionEnd = end
	b.buf.SetOffset(end)
	b.syncCallback()
}

// SelectionRange returns the current selection start and end byte offsets.
func (b *TextControlBase[T]) SelectionRange() (int, int) {
	return b.selectionStart, b.selectionEnd
}

// SelectedText returns the text currently covered by the local selection.
func (b *TextControlBase[T]) SelectedText() string {
	if b.isMasked() {
		return ""
	}
	if b.selectionStart == b.selectionEnd {
		return ""
	}
	start, end := b.selectionStart, b.selectionEnd
	if start > end {
		start, end = end, start
	}
	val := b.buf.Value()
	if start < 0 || end > len(val) {
		return ""
	}
	return val[start:end]
}

// --- cursor.Provider ---------------------------------------------------------

// CursorState implements cursor.Provider. It returns the terminal-cell
// coordinate of the caret within the host's content box, derived from the
// IFC fragment tree via cursor.FromTextFragment.
func (b *TextControlBase[T]) CursorState() cursor.State {
	// If the buffer version or layout size has changed since the last time the cursor was
	// rendered, we must recalculate the cursor position.
	sizeChanged := false
	if d := b.host.OwnerDocument(); d != nil {
		if v := d.DefaultView(); v != nil {
			var bounds geom.Rect
			var found bool
			if p, ok := v.(interface {
				GetScrolledAbsoluteBounds(n dom.Node) (geom.Rect, geom.Rect, bool)
			}); ok {
				bounds, _, found = p.GetScrolledAbsoluteBounds(b.host)
			}
			if found && bounds.Size != b.lastKnownBounds.Size {
				sizeChanged = true
			}
		}
	}

	if b.buf.Version() != b.lastRenderedVersion || b.buf.ByteOffset() != b.lastSyncedOffset || sizeChanged {
		// Update cached coordinates from the live fragment tree.
		if d := b.host.OwnerDocument(); d != nil {
			if v := d.DefaultView(); v != nil {
				// Use the View to find cell coordinates for the current buffer offset.
				displayOffset := b.bufferToDisplayOffset(b.buf.ByteOffset())
				pos, ok := v.GetCaretPosition(b.ContentElement, displayOffset)
				if ok {
					b.lastKnownCX = pos.X
					b.lastKnownCY = pos.Y
					b.lastSyncedOffset = b.buf.ByteOffset()
					b.lastRenderedVersion = b.buf.Version()
				}
			}
		}
	}

	// Hardware cursor is only visible if the host element is focused.
	focused := false
	if doc := b.host.OwnerDocument(); doc != nil {
		focused = doc.IsFocused(b.host)
	}

	// Add the host's border and padding insets.
	var insetLeft, insetTop int
	if doc := b.host.OwnerDocument(); doc != nil {
		if v := doc.DefaultView(); v != nil {
			if cs := v.GetComputedStyle(b.host); cs != nil {
				bw := cs.Border.Widths()
				insetLeft = bw.Left + cs.Padding.Left
				insetTop = bw.Top + cs.Padding.Top
			}
		}
	}

	// Coordinates are relative to the host's content box origin.
	return cursor.State{
		Visible: focused,
		X:       insetLeft + b.lastKnownCX,
		Y:       insetTop + b.lastKnownCY,
		Style: style.Cursor{
			Shape: style.Some(style.CursorBar),
			Blink: style.Some(true),
		},
	}
}

// handleMouseDown handles a left-button mouse-down event, translating the
// screen-space click coordinates to a buffer byte offset while accounting for
// the host's border+padding inset and current scroll offset.
func (b *TextControlBase[T]) handleMouseDown(ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	me, ok := ev.(*event.MouseEvent)
	if !ok {
		return
	}
	if me.Button != event.ButtonLeft {
		return
	}

	// Stop propagation to prevent the Document from starting its own generic
	// selection drag.
	ev.StopPropagation()

	v := b.host.OwnerDocument().DefaultView()
	if v == nil {
		return
	}

	cs := v.GetComputedStyle(b.host)
	if cs == nil {
		return
	}
	bw := cs.Border.Widths()
	insetLeft := bw.Left + cs.Padding.Left
	insetTop := bw.Top + cs.Padding.Top

	scrollX, scrollY := b.host.Scroll()

	targetX := me.Local.X - insetLeft + scrollX
	targetY := me.Local.Y - insetTop + scrollY

	offset := b.displayToBufferOffset(v.ByteOffsetAtPoint(b.ContentElement, targetX, targetY))

	// Clamp to buffer length. Multiline controls have a trailing <br> in the
	// UA tree that can produce an off-by-one offset; single-line controls are
	// naturally bounded.
	if maxLen := len(b.buf.Value()); offset > maxLen {
		offset = maxLen
	}

	b.buf.SetOffset(offset)
	b.selectionStart = offset
	b.selectionEnd = offset
	b.isDragging = true

	// Register global document listeners for dragging.
	doc := b.host.OwnerDocument()
	b.clearDragSubscriptions()
	b.mouseMoveSub = doc.AddEventListener(event.EventMouseMove, b.handleMouseMove)
	b.mouseUpSub = doc.AddEventListener(event.EventMouseUp, b.handleMouseUp)

	b.syncCallback()
}

func (b *TextControlBase[T]) handleMouseMove(ev event.Event) {
	if !b.isDragging {
		return
	}
	me, ok := ev.(*event.MouseEvent)
	if !ok {
		return
	}

	v := b.host.OwnerDocument().DefaultView()
	if v == nil {
		return
	}

	cs := v.GetComputedStyle(b.host)
	if cs == nil {
		return
	}
	bw := cs.Border.Widths()
	insetLeft := bw.Left + cs.Padding.Left
	insetTop := bw.Top + cs.Padding.Top

	scrollX, scrollY := b.host.Scroll()

	// Convert global mouse position to local coordinates.
	// We need to account for the host's absolute screen position.
	hostRect, ok := b.host.GetBoundingClientRect()
	if !ok {
		return
	}

	targetX := me.Screen.X - hostRect.Origin.X - insetLeft + scrollX
	targetY := me.Screen.Y - hostRect.Origin.Y - insetTop + scrollY

	offset := b.displayToBufferOffset(v.ByteOffsetAtPoint(b.ContentElement, targetX, targetY))
	if maxLen := len(b.buf.Value()); offset > maxLen {
		offset = maxLen
	}

	b.selectionEnd = offset
	b.buf.SetOffset(offset)
	b.needsScrollIntoView = true
	b.syncCallback()
}

func (b *TextControlBase[T]) handleMouseUp(_ event.Event) {
	if !b.isDragging {
		return
	}
	b.isDragging = false
	b.clearDragSubscriptions()
}

func (b *TextControlBase[T]) clearDragSubscriptions() {
	if b.mouseMoveSub != nil {
		b.mouseMoveSub.Cancel()
		b.mouseMoveSub = nil
	}
	if b.mouseUpSub != nil {
		b.mouseUpSub.Cancel()
		b.mouseUpSub = nil
	}
}

// ProvidesCursor implements dom.Element.
func (b *TextControlBase[T]) ProvidesCursor() bool {
	return true
}

// ScrollCursorIntoView implements dom.Element.
func (b *TextControlBase[T]) ScrollCursorIntoView() {
	v := b.host.OwnerDocument().DefaultView()
	if v == nil {
		return
	}

	// Check if view provides absolute bounds and ancestor clipping bounds.
	// This lets us scroll content relative to the visible region of the control.
	var bounds, clip geom.Rect
	var found bool
	if p, ok := v.(interface {
		GetScrolledAbsoluteBounds(n dom.Node) (geom.Rect, geom.Rect, bool)
	}); ok {
		bounds, clip, found = p.GetScrolledAbsoluteBounds(b.host)
	}

	if found {
		// Detect layout/position/resize changes (such as when a sidebar collapses/expands).
		// If the absolute bounds (scrolled origin or size) changed from a previously cached non-empty bounds,
		// we force scroll-into-view to make sure the cursor remains visible.
		if b.lastKnownBounds.Size.Width > 0 && b.lastKnownBounds.Size.Height > 0 && bounds != b.lastKnownBounds {
			b.needsScrollIntoView = true
		}
	}

	if !b.needsScrollIntoView {
		if found {
			b.lastKnownBounds = bounds
		}
		return
	}
	b.needsScrollIntoView = false

	// Ensure lastKnownCX/Y are up to date.
	b.CursorState()
	cx, cy := b.lastKnownCX, b.lastKnownCY

	size, ok := v.GetSize(b.host)
	cs := v.GetComputedStyle(b.host)
	if !ok || cs == nil {
		if found {
			b.lastKnownBounds = bounds
		}
		return
	}
	bw := cs.Border.Widths()
	width := size.Width - bw.Left - bw.Right - cs.Padding.Left - cs.Padding.Right
	height := size.Height - bw.Top - bw.Bottom - cs.Padding.Top - cs.Padding.Bottom

	if found {
		var viewportSize geom.Size
		if vp, ok := v.(interface{ ViewportSize() geom.Size }); ok {
			viewportSize = vp.ViewportSize()
		}

		if viewportSize.Width > 0 && viewportSize.Height > 0 {
			viewportRect := geom.Rect{
				Origin: geom.Point{X: 0, Y: 0},
				Size:   viewportSize,
			}
			// Intersect the ancestor clip with the screen viewport.
			clip = clip.Intersect(viewportRect)

			// The host content box in screen coordinates.
			contentBox := geom.Rect{
				Origin: geom.Point{
					X: bounds.Origin.X + bw.Left + cs.Padding.Left,
					Y: bounds.Origin.Y + bw.Top + cs.Padding.Top,
				},
				Size: geom.Size{
					Width:  width,
					Height: height,
				},
			}

			// Check for scrollbar presence to adjust usable width/height.
			adjustedWidth := width
			adjustedHeight := height
			if pf, ok := v.(interface {
				GetFragment(dom.Node) *layout.Fragment
			}); ok {
				if frag := pf.GetFragment(b.host); frag != nil {
					if frag.HasScrollbarX {
						adjustedHeight = max(0, adjustedHeight-1)
					}
					if frag.HasScrollbarY {
						adjustedWidth = max(0, adjustedWidth-1)
					}
				}
			}

			contentBox.Size.Width = adjustedWidth
			contentBox.Size.Height = adjustedHeight

			// The visible content box is the intersection of the content box with the clipped area.
			visibleBox := contentBox.Intersect(clip)

			// Current scroll.
			sx, sy := b.host.Scroll()

			// New scroll.
			nsx, nsy := sx, sy

			if visibleBox.Size.Width > 0 && visibleBox.Size.Height > 0 {
				// Horizontal scroll bounds.
				if !b.isMultiline {
					minSX := contentBox.Origin.X + cx - (visibleBox.Origin.X + visibleBox.Size.Width - 1)
					maxSX := contentBox.Origin.X + cx - visibleBox.Origin.X
					if nsx < minSX {
						nsx = minSX
					} else if nsx > maxSX {
						nsx = maxSX
					}
				} else {
					nsx = 0
				}

				// Vertical scroll bounds.
				minSY := contentBox.Origin.Y + cy - (visibleBox.Origin.Y + visibleBox.Size.Height - 1)
				maxSY := contentBox.Origin.Y + cy - visibleBox.Origin.Y
				if nsy < minSY {
					nsy = minSY
				} else if nsy > maxSY {
					nsy = maxSY
				}
			}

			// Clamp to max possible scroll to handle shrinking content.
			// MaxScroll maxX/maxY are calculated based on the layout viewport sizes.
			// contentWidth/Height = maxScroll + layoutViewportSize.
			maxX, maxY := v.GetMaxScroll(b.host)
			contentWidth := maxX + adjustedWidth
			contentHeight := maxY + adjustedHeight

			maxSX := max(0, contentWidth-visibleBox.Size.Width)
			maxSY := max(0, contentHeight-visibleBox.Size.Height)

			nsx = max(0, min(nsx, maxSX))
			nsy = max(0, min(nsy, maxSY))

			if nsx != sx || nsy != sy {
				b.host.ScrollTo(nsx, nsy)
			}
			b.lastKnownBounds = bounds
			return
		}
	}

	// Fallback/original behavior when absolute layout queries are not supported.
	// Current scroll.
	sx, sy := b.host.Scroll()

	// New scroll.
	nsx, nsy := sx, sy

	if !b.isMultiline {
		if cx < sx {
			nsx = cx
		} else if cx >= sx+width {
			nsx = cx - width + 1
		}
	} else {
		// Multiline (TextArea) should not scroll horizontally as it wraps.
		nsx = 0
	}

	if cy < sy {
		nsy = cy
	} else if cy >= sy+height {
		nsy = cy - height + 1
	}

	// Clamp to max possible scroll to handle shrinking content.
	maxSX, maxSY := v.GetMaxScroll(b.host)
	nsx = max(0, min(nsx, maxSX))
	nsy = max(0, min(nsy, maxSY))

	if nsx != sx || nsy != sy {
		b.host.ScrollTo(nsx, nsy)
	}
}

// handleKeyDown processes a keydown event and routes it to the appropriate
// buffer operation.
func (b *TextControlBase[T]) handleKeyDown(ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	ke, ok := ev.(*event.KeyEvent)
	if !ok {
		return
	}

	shift := ke.Mod&key.ModShift != 0
	ctrl := ke.Mod&key.ModCtrl != 0

	switch {
	case ke.MatchString("backspace"):
		if !b.maybeDeleteSelection(ke) {
			b.buf.DeletePrevious()
		}
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.buf.ByteOffset()
		b.syncCallback()
		b.emitInput()
		ke.PreventDefault()
	case ke.MatchString("delete"):
		if !b.maybeDeleteSelection(ke) {
			b.buf.DeleteNext()
		}
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.buf.ByteOffset()
		b.syncCallback()
		b.emitInput()
		ke.PreventDefault()
	case ke.Code == key.KeyLeft:
		b.buf.MoveLeft()
		if shift {
			b.selectionEnd = b.buf.ByteOffset()
		} else {
			b.selectionStart = b.buf.ByteOffset()
			b.selectionEnd = b.buf.ByteOffset()
		}
		b.syncCallback()
		ke.PreventDefault()
	case ke.Code == key.KeyRight:
		b.buf.MoveRight()
		if shift {
			b.selectionEnd = b.buf.ByteOffset()
		} else {
			b.selectionStart = b.buf.ByteOffset()
			b.selectionEnd = b.buf.ByteOffset()
		}
		b.syncCallback()
		ke.PreventDefault()
	case ke.Code == key.KeyUp:
		if b.isMultiline {
			b.moveUp()
			if shift {
				b.selectionEnd = b.buf.ByteOffset()
			} else {
				b.selectionStart = b.buf.ByteOffset()
				b.selectionEnd = b.buf.ByteOffset()
			}
			b.syncCallback()
		}
		ke.PreventDefault()
	case ke.Code == key.KeyDown:
		if b.isMultiline {
			b.moveDown()
			if shift {
				b.selectionEnd = b.buf.ByteOffset()
			} else {
				b.selectionStart = b.buf.ByteOffset()
				b.selectionEnd = b.buf.ByteOffset()
			}
			b.syncCallback()
		}
		ke.PreventDefault()
	case ke.Code == key.KeyEnter:
		if b.isMultiline {
			b.maybeDeleteSelection(ke)
			b.buf.Insert("\n")
			b.selectionStart = b.buf.ByteOffset()
			b.selectionEnd = b.buf.ByteOffset()
			b.syncCallback()
			b.emitInput()
			ke.PreventDefault()
		}
		// single-line: do not prevent so the engine can handle submit
	case ke.Code == key.KeyHome:
		b.buf.MoveToStart()
		if shift {
			b.selectionEnd = b.buf.ByteOffset()
		} else {
			b.selectionStart = b.buf.ByteOffset()
			b.selectionEnd = b.buf.ByteOffset()
		}
		b.syncCallback()
		ke.PreventDefault()
	case ke.Code == key.KeyEnd:
		b.buf.MoveToEnd()
		if shift {
			b.selectionEnd = b.buf.ByteOffset()
		} else {
			b.selectionStart = b.buf.ByteOffset()
			b.selectionEnd = b.buf.ByteOffset()
		}
		b.syncCallback()
		ke.PreventDefault()
	case (ke.Code == 'a' || ke.Code == 'A') && ctrl:
		b.selectionStart = 0
		b.selectionEnd = len(b.buf.Value())
		b.buf.SetOffset(b.selectionEnd)
		b.syncCallback()
		ke.PreventDefault()
	case ke.MatchString("ctrl+w"), ke.MatchString("alt+backspace"):
		if !b.maybeDeleteSelection(ke) {
			b.buf.DeleteWordPrevious()
		}
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.buf.ByteOffset()
		b.syncCallback()
		b.emitInput()
		ke.PreventDefault()
	case ke.MatchString("ctrl+k"):
		// Delete from cursor to end of buffer.
		if !b.maybeDeleteSelection(ke) {
			b.buf.DeleteWordNext()
		}
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.buf.ByteOffset()
		b.syncCallback()
		b.emitInput()
		ke.PreventDefault()
	case ke.MatchString("ctrl+u"):
		// Delete from start of buffer to cursor.
		if !b.maybeDeleteSelection(ke) {
			b.buf.DeleteWordPrevious()
		}
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.buf.ByteOffset()
		b.syncCallback()
		b.emitInput()
		ke.PreventDefault()
	default:
		// Printable character: insert if non-empty Text field and no ctrl/alt.
		if ke.Text != "" && !ctrl && ke.Mod&key.ModAlt == 0 && ke.Mod&key.ModMeta == 0 {
			b.maybeDeleteSelection(ke)
			b.buf.Insert(ke.Text)
			b.selectionStart = b.buf.ByteOffset()
			b.selectionEnd = b.buf.ByteOffset()
			b.syncCallback()
			b.emitInput()
			ke.PreventDefault()
		}
	}
}

func (b *TextControlBase[T]) handlePaste(ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	ce, ok := ev.(*event.ClipboardEvent)
	if !ok {
		return
	}

	text := ce.Text()
	if text == "" {
		return
	}

	b.maybeDeleteSelection(nil)
	b.buf.Insert(text)
	b.selectionStart = b.buf.ByteOffset()
	b.selectionEnd = b.buf.ByteOffset()
	b.syncCallback()

	// Dispatch TypeInput
	b.emitInput()

	ev.PreventDefault()
}

func (b *TextControlBase[T]) handleCopy(ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	ce, ok := ev.(*event.ClipboardEvent)
	if !ok {
		return
	}
	if b.isMasked() {
		delete(ce.Items, event.MimeTextPlain)
		ev.PreventDefault()
		ev.StopPropagation()
		return
	}

	text := b.SelectedText()
	if text != "" {
		ce.SetText(text)
		ev.PreventDefault()
	}
}

func (b *TextControlBase[T]) handleCut(ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	ce, ok := ev.(*event.ClipboardEvent)
	if !ok {
		return
	}
	if b.isMasked() {
		delete(ce.Items, event.MimeTextPlain)
		ev.PreventDefault()
		ev.StopPropagation()
		return
	}

	text := b.SelectedText()
	if text == "" {
		return
	}

	ce.SetText(text)
	b.buf.DeleteRange(b.selectionStart, b.selectionEnd)
	b.selectionStart = b.buf.ByteOffset()
	b.selectionEnd = b.buf.ByteOffset()
	b.syncCallback()

	// Dispatch TypeInput
	b.emitInput()

	ev.PreventDefault()
}

func (b *TextControlBase[T]) maybeDeleteSelection(_ *event.KeyEvent) bool {
	if b.selectionStart == b.selectionEnd {
		return false
	}
	b.buf.DeleteRange(b.selectionStart, b.selectionEnd)
	return true
}

func (b *TextControlBase[T]) notifySelectionChange() {
	if b.selectionStart == b.lastNotifiedSelStart && b.selectionEnd == b.lastNotifiedSelEnd {
		return
	}
	b.lastNotifiedSelStart = b.selectionStart
	b.lastNotifiedSelEnd = b.selectionEnd
	b.host.DispatchEvent(event.NewSelectionChange(b.selectionStart, b.selectionEnd))
}

// UpdateSelectionRange programmatically updates the document's selection
// based on the control's local selectionStart/selectionEnd offsets.
// It maps byte offsets to (Node, runeOffset) pairs within the UA subtree.
func (b *TextControlBase[T]) UpdateSelectionRange() {
	maxLen := len(b.buf.Value())
	if b.selectionStart < 0 {
		b.selectionStart = 0
	} else if b.selectionStart > maxLen {
		b.selectionStart = maxLen
	}
	if b.selectionEnd < 0 {
		b.selectionEnd = 0
	} else if b.selectionEnd > maxLen {
		b.selectionEnd = maxLen
	}

	if b.selectionStart == b.selectionEnd {
		// Ensure local selection state stays in sync with the buffer's cursor
		// position for programmatic moves (SetValue, manual Buffer().SetOffset).
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.buf.ByteOffset()

		// If we own the selection, clear it.
		// A simple way is to check if the first range starts in our ContentElement.
		if doc := b.host.OwnerDocument(); doc != nil {
			sel := doc.Selection()
			if sel.RangeCount() > 0 {
				r := sel.GetRangeAt(0)
				if b.isNodeInUASubtree(r.StartContainer()) {
					sel.RemoveAllRanges()
				}
			}
		}
		b.notifySelectionChange()
		return
	}

	if doc := b.host.OwnerDocument(); doc != nil {
		sel := doc.Selection()
		startOffset := b.selectionStart
		endOffset := b.selectionEnd
		if startOffset > endOffset {
			startOffset, endOffset = endOffset, startOffset
		}

		startNode, startRune := b.resolveOffset(b.bufferToDisplayOffset(startOffset))
		endNode, endRune := b.resolveOffset(b.bufferToDisplayOffset(endOffset))

		if startNode != nil && endNode != nil {
			// Optimization: Create the range and set its bounds BEFORE adding it to the
			// selection. This ensures we only trigger one 'selectionchange' event and
			// avoid redundant snapshot allocations in the dispatcher.
			r := doc.CreateRange()
			r.SetStart(startNode, startRune)
			r.SetEnd(endNode, endRune)

			sel.RemoveAllRanges()
			sel.AddRange(r)
		}
	}
	b.notifySelectionChange()
}

func (b *TextControlBase[T]) isNodeInUASubtree(n dom.Node) bool {
	return dom.IsUANode(n)
}

type isPlaceholderElement interface {
	IsPlaceholder() bool
}

func (b *TextControlBase[T]) resolveOffset(targetByteOffset int) (dom.Node, int) {
	currByte := 0
	childIdx := 0

	for child := b.ContentElement.FirstChild(); child != nil; child = child.NextSibling() {
		// Skip visual placeholder elements (e.g. gray placeholder text).
		if p, ok := child.(isPlaceholderElement); ok && p.IsPlaceholder() {
			continue
		}

		if t, ok := child.(dom.TextNode); ok {
			data := t.Data()
			byteLen := len(data)

			if targetByteOffset >= currByte && targetByteOffset <= currByte+byteLen {
				// At start or strictly inside.
				rel := targetByteOffset - currByte
				runeOffset := 0
				for i := range data {
					if i >= rel {
						break
					}
					runeOffset++
				}
				return t, runeOffset
			}
			currByte += byteLen
		} else if el, ok := child.(dom.Element); ok && el.TagName() == "br" {
			// Content <br> represents exactly 1 byte (\n).
			// Placeholder <br> is 0 bytes.
			isPlaceholderBr := false
			if p, ok := el.(interface{ IsPlaceholderBr() bool }); ok {
				isPlaceholderBr = p.IsPlaceholderBr()
			}

			if !isPlaceholderBr {
				if currByte == targetByteOffset {
					// Position before this \n.
					return b.ContentElement, childIdx
				}
				currByte++ // \n
			} else {
				// Placeholder <br>.
				if currByte == targetByteOffset {
					return b.ContentElement, childIdx
				}
			}
		}
		childIdx++
	}

	// Fallback to end of ContentElement.
	return b.ContentElement, childIdx
}

// --- Vertical navigation helpers --------------------------------------------

// ContentElement returns the fragment for the inner div, whose direct
// children are IFC line-boxes suitable for cursor.FromTextFragment.
func (b *TextControlBase[T]) moveUp() {
	v := b.host.OwnerDocument().DefaultView()
	if v == nil {
		return
	}

	// We need a fresh cursor state calculation to ensure lastKnownCX/Y are up to date.
	b.CursorState()
	offset := v.MoveCursorVertically(b.ContentElement, b.buf.ByteOffset(), -1, b.lastKnownCX, b.lastKnownCY)
	b.buf.SetOffset(offset)
}

func (b *TextControlBase[T]) moveDown() {
	v := b.host.OwnerDocument().DefaultView()
	if v == nil {
		return
	}

	// We need a fresh cursor state calculation to ensure lastKnownCX/Y are up to date.
	b.CursorState()
	offset := v.MoveCursorVertically(b.ContentElement, b.buf.ByteOffset(), 1, b.lastKnownCX, b.lastKnownCY)
	if maxLen := len(b.buf.Value()); offset > maxLen {
		offset = maxLen
	}
	b.buf.SetOffset(offset)
}

// uaPlaceholderElement is a UA-internal element used to display placeholder
// text in InputElement and TextAreaElement.
type uaPlaceholderElement struct {
	elementBase[uaPlaceholderElement]
}

func (p *uaPlaceholderElement) IsPlaceholder() bool { return true }

var (
	DefaultPlaceholderGray = color.RGBA{136, 136, 136, 255} // #888888

	defaultPlaceholderStyle   = style.S().Display(style.DisplayInline)
	intrinsicPlaceholderStyle = style.S().Display(style.DisplayInline)
)

func newPlaceholder(doc dom.Document, text string, s style.Style) *uaPlaceholderElement {
	p := &uaPlaceholderElement{}
	el := doc.CreateElement("ua-placeholder", p)
	p.initBase(el, p, defaultPlaceholderStyle, intrinsicPlaceholderStyle)
	p.Style(s)
	el.AppendChild(doc.CreateTextNode(text, nil))
	return p
}

// Buffer returns the underlying editor buffer.
func (b *TextControlBase[T]) Buffer() *text.Buffer {
	return b.buf
}

// SyncBuffer propagates the current buffer state to the UA text node and marks
// layout dirty. Call this after any direct mutation of Buffer().
func (b *TextControlBase[T]) SyncBuffer() {
	if b.syncCallback != nil {
		b.syncCallback()
	}
}
