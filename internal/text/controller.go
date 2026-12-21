package text

import (
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Owner is the editable element that receives the controller's events.
type Owner interface {
	dom.Element
}

type placeholderBreak interface{ IsPlaceholderBr() bool }

type Controller struct {
	owner          Owner
	ContentElement dom.Element
	buf            *Buffer
	preedit        *preedit
	composing      bool
	isMultiline    bool
	preferLineEnd  bool
	syncCallback   func()

	// lastKnownCX/Y track the caret position in content-box coordinates at the
	// time of the last layout.
	lastKnownCX float32
	lastKnownCY float32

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
	// selectionEnd) offsets dispatched via EventSelectionChange on b.owner.
	lastNotifiedSelStart int
	lastNotifiedSelEnd   int

	// isDragging is true during a mouse selection drag.
	isDragging bool

	// dragPointerID is the pointer that captured the owner for the drag.
	dragPointerID int32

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

func (b *Controller) bufferToDisplayOffset(offset int) int {
	if b.toDisplayOffsetFn != nil {
		return b.toDisplayOffsetFn(offset)
	}
	return offset
}

func (b *Controller) displayToBufferOffset(offset int) int {
	if b.fromDisplayOffsetFn != nil {
		return b.fromDisplayOffsetFn(offset)
	}
	return offset
}

func (b *Controller) isMasked() bool {
	return b.isMaskedFn != nil && b.isMaskedFn()
}

// beforeEdit dispatches the trusted beforeinput event for a pending edit and
// reports whether the edit may proceed. Composition edits cannot be canceled.
func (b *Controller) beforeEdit(inputType event.InputType, data string, composing bool) bool {
	before := event.NewBeforeInput(inputType, data, composing)
	before.Value = b.buf.Value()
	internaldom.Fire(b.owner, before)

	return composing || !before.DefaultPrevented()
}

// afterEdit reports a finished edit to the change handler and dispatches the
// trusted input event. Provisional composition text never reaches the change
// handler, and input events report the value Value() returns.
func (b *Controller) afterEdit(inputType event.InputType, data string, composing bool) {
	val := b.CommittedValue()
	if b.onChange != nil && !composing {
		b.onChange(val)
	}
	internaldom.Fire(b.owner, event.NewTypedInput(inputType, data, val, composing))
}

// edit runs one user edit: beforeinput, the mutation, then input. A canceled
// beforeinput leaves the buffer, selection and listeners untouched.
func (b *Controller) edit(inputType event.InputType, data string, mutate func()) bool {
	if !b.beforeEdit(inputType, data, false) {
		return false
	}

	mutate()
	b.afterEdit(inputType, data, false)

	return true
}

// Init initialises the base with its dependencies.
// owner is the outer dom.Element (the shadow host for the control).
// ContentElement is the inner block element whose IFC children form the text layout.
// buf is the editor buffer.
// isMultiline distinguishes textarea (true) from input (false).
// sync is the concrete element's sync callback.
func (b *Controller) Init(
	owner Owner,
	content dom.Element,
	buf *Buffer,
	isMultiline bool,
	sync func(),
) {
	b.owner = owner
	b.ContentElement = content
	b.buf = buf
	b.isMultiline = isMultiline
	b.syncCallback = sync
	if ls, ok := owner.(internaldom.ListenerStorage); ok {
		internaldom.SetCompositionFinisher(ls, b.finishComposition)
		internaldom.SetEditableClipboard(ls, &clipboardHooks{control: b})
	}
	b.lastRenderedVersion = -1 // force first paint
	b.lastSyncedOffset = -1    // force first cursor calc
	b.selectionStart = buf.ByteOffset()
	b.selectionEnd = buf.ByteOffset()
	b.lastNotifiedSelStart = b.selectionStart
	b.lastNotifiedSelEnd = b.selectionEnd
}

// WireTextControlEvents wires up default key bindings and mouse events.
func (b *Controller) WireTextControlEvents() {
	b.owner.AddEventListener(event.EventFocus, func(event.Event) {
		b.needsScrollIntoView = true
		b.UpdateSelectionRange()
	})

	b.owner.AddEventListener(event.EventBlur, func(event.Event) { b.abortComposition() })
	b.owner.AddEventListener(event.EventMouseDown, b.handleMouseDown)
	b.owner.AddEventListener(event.EventPointerDown, b.handlePointerDown)
	b.owner.AddEventListener(event.EventPointerMove, b.handlePointerMove)
	b.owner.AddEventListener(event.EventPointerUp, b.handlePointerEnd)
	b.owner.AddEventListener(event.EventLostPointerCapture, b.handlePointerEnd)
	b.owner.AddEventListener(event.EventKeyDown, b.handleKeyDown)
}

// HandleDefaultAction performs post-dispatch default actions for the text
// control (e.g., inserting pasted text) unless a listener called PreventDefault().
// The end of an input method session is not a default action: the host runs
// the registered composition finisher before it dispatches compositionend.
func HandleDefaultAction(b *Controller, ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	if ce, ok := ev.(*event.CompositionEvent); ok {
		b.composition(ce)
	}
}

// PrefersLineEnd reports whether the caret belongs to the preceding visual
// row at a soft wrap. Explicit newlines always start a new row.
func PrefersLineEnd(b *Controller, offset int) bool {
	if !b.preferLineEnd || offset != b.selectionEnd || b.buf.gapStart == 0 {
		return false
	}
	return b.buf.content[b.buf.gapStart-1] != '\n'
}

func (b *Controller) setLineAffinity(x float32) {
	end := b.isMultiline && x > 0
	if b.preferLineEnd != end {
		b.preferLineEnd = end
		b.InvalidateCaret()
	}
}

// SetSelectionRange sets the selection to the given byte offsets.
// It moves the cursor to end and triggers a sync.
func (b *Controller) SetSelectionRange(start, end int) {
	if internaldom.CheckPhases {
		internaldom.AssertMutable(b.owner)
	}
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
	b.setLineAffinity(0)
	b.buf.SetOffset(end)
	b.syncCallback()
}

// SelectionRange returns the current selection start and end byte offsets.
func (b *Controller) SelectionRange() (int, int) {
	return b.selectionStart, b.selectionEnd
}

// SelectedText returns the text currently covered by the local selection.
func (b *Controller) SelectedText() string {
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

// CaretPosition returns the unscrolled caret cell relative to the control's border box.
func (b *Controller) CaretPosition() geom.Point {
	layout := b.caretLayout()
	if layout == nil {
		return geom.Point{X: b.lastKnownCX, Y: b.lastKnownCY}
	}
	border, ok := layout.BoundingClientRect(b.owner)
	b.updateCaret(layout, ok && border.Size != b.lastKnownBounds.Size)
	content, hasContent := layout.ContentRect(b.owner)
	caret := geom.Point{X: b.lastKnownCX, Y: b.lastKnownCY}
	if ok && hasContent {
		caret.X += content.Origin.X - border.Origin.X
		caret.Y += content.Origin.Y - border.Origin.Y
	}
	return caret
}

func (b *Controller) caretLayout() CaretLayout {
	return internaldom.CaretLayoutFor(b.owner.OwnerDocument())
}

func (b *Controller) updateCaret(layout CaretLayout, resized bool) {
	offset, version := b.buf.ByteOffset(), b.buf.Version()
	if !resized && offset == b.lastSyncedOffset && version == b.lastRenderedVersion {
		return
	}
	position, ok := layout.GetCaretPosition(b.ContentElement, b.bufferToDisplayOffset(offset))
	if !ok {
		return
	}
	b.lastKnownCX = position.X
	b.lastKnownCY = position.Y
	b.lastSyncedOffset = offset
	b.lastRenderedVersion = version
}

// handleMouseDown handles a left-button mouse-down event, translating the
// screen-space click coordinates to a buffer byte offset while accounting for
// the host's border+padding inset and current scroll offset.
func (b *Controller) handleMouseDown(ev event.Event) {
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
	b.abortComposition()

	ev.StopPropagation()

	v := b.caretLayout()
	if v == nil {
		return
	}

	border, hasBorder := v.BoundingClientRect(b.owner)
	content, hasContent := v.ContentRect(b.owner)
	if !hasBorder || !hasContent {
		return
	}
	inset := geom.Point{X: content.Origin.X - border.Origin.X, Y: content.Origin.Y - border.Origin.Y}

	scrollX, scrollY := b.owner.Scroll()

	targetX := me.Local.X - inset.X + scrollX
	targetY := me.Local.Y - inset.Y + scrollY

	offset := b.displayToBufferOffset(v.ByteOffsetAtPoint(b.ContentElement, targetX, targetY))

	// Clamp to buffer length. Multiline controls have a trailing <br> in the
	// UA tree that can produce an off-by-one offset; single-line controls are
	// naturally bounded.
	if maxLen := len(b.buf.Value()); offset > maxLen {
		offset = maxLen
	}

	b.setLineAffinity(targetX)
	b.buf.SetOffset(offset)
	b.selectionStart = offset
	b.selectionEnd = offset
	b.isDragging = true

	b.syncCallback()
}

// handlePointerDown captures the pointer of a primary-button press so the
// drag that follows keeps reaching the control outside its bounds.
func (b *Controller) handlePointerDown(ev event.Event) {
	pe, ok := ev.(*event.PointerEvent)
	if !ok || ev.DefaultPrevented() || pe.Button != event.ButtonLeft {
		return
	}

	b.dragPointerID = pe.PointerID
	_ = b.owner.SetPointerCapture(pe.PointerID)
}

// handlePointerMove extends the selection to the pointer while a drag runs.
func (b *Controller) handlePointerMove(ev event.Event) {
	if !b.isDragging {
		return
	}
	me, ok := ev.(*event.PointerEvent)
	if !ok {
		return
	}
	if !me.Buttons.Has(event.ButtonsPrimary) {
		b.endDrag()

		return
	}

	v := b.caretLayout()
	if v == nil {
		return
	}

	scrollX, scrollY := b.owner.Scroll()
	content, ok := v.ContentRect(b.owner)
	if !ok {
		return
	}
	targetX := me.Screen.X - content.Origin.X + scrollX
	targetY := me.Screen.Y - content.Origin.Y + scrollY

	offset := b.displayToBufferOffset(v.ByteOffsetAtPoint(b.ContentElement, targetX, targetY))
	if maxLen := len(b.buf.Value()); offset > maxLen {
		offset = maxLen
	}

	b.setLineAffinity(targetX)
	b.selectionEnd = offset
	b.buf.SetOffset(offset)
	b.needsScrollIntoView = true
	b.syncCallback()
}

// handlePointerEnd finishes the drag when the button is released or the
// capture is lost.
func (b *Controller) handlePointerEnd(event.Event) {
	b.endDrag()
}

// endDrag stops extending the selection and releases the pointer capture.
func (b *Controller) endDrag() {
	if !b.isDragging {
		return
	}

	b.isDragging = false
	if b.owner.HasPointerCapture(b.dragPointerID) {
		_ = b.owner.ReleasePointerCapture(b.dragPointerID)
	}
}

// ProvidesCursor implements dom.CaretOwner.
func (b *Controller) ProvidesCursor() bool {
	return true
}

// ScrollCursorIntoView implements dom.CaretOwner.
func (b *Controller) ScrollCursorIntoView() {
	layout := b.caretLayout()
	if layout == nil {
		return
	}
	bounds, clip, hasClip := layout.GetScrolledAbsoluteBounds(b.owner)
	previous := b.lastKnownBounds
	if hasClip {
		b.lastKnownBounds = bounds
	}
	moved := hasClip && previous.Size.Width > 0 && previous.Size.Height > 0 && bounds != previous
	if !moved && !b.needsScrollIntoView {
		return
	}
	b.needsScrollIntoView = false
	content, ok := layout.ContentRect(b.owner)
	if !ok {
		return
	}
	b.updateCaret(layout, hasClip && bounds.Size != previous.Size)
	visible := content
	if hasClip {
		viewport := layout.ViewportSize()
		if viewport.Width > 0 && viewport.Height > 0 {
			visible = content.Intersect(clip)
			if _, childClip, found := layout.GetScrolledAbsoluteBounds(b.ContentElement); found {
				visible = bounds.Intersect(childClip)
			}
			visible = visible.Intersect(geom.Rect{Size: viewport})
		}
	}
	x, y := b.owner.Scroll()
	nextX, nextY := x, y
	if visible.Size.Width > 0 && visible.Size.Height > 0 {
		nextX = scrollToReveal(x, content.Origin.X+b.lastKnownCX-visible.Origin.X, visible.Size.Width)
		nextY = scrollToReveal(y, content.Origin.Y+b.lastKnownCY-visible.Origin.Y, visible.Size.Height)
		if b.isMultiline {
			nextX = 0
		}
	}
	maxX, maxY := layout.MaxScroll(b.owner)
	nextX = max(0, min(nextX, maxX+max(0, content.Size.Width-visible.Size.Width)))
	nextY = max(0, min(nextY, maxY+max(0, content.Size.Height-visible.Size.Height)))
	if x != nextX || y != nextY {
		internaldom.ApplyLayoutScroll(b.owner, nextX, nextY)
	}
}

func scrollToReveal(scroll, caret, visibleSize float32) float32 {
	return max(caret-visibleSize+1, min(scroll, caret))
}

// handleKeyDown processes a keydown event and routes it to the appropriate
// buffer operation.
func (b *Controller) handleKeyDown(ev event.Event) {
	if ev.DefaultPrevented() {
		return
	}
	ke, ok := ev.(*event.KeyEvent)
	if !ok || ke.IsComposing || b.preedit != nil {
		return
	}

	shift := ke.Mod&key.ModShift != 0
	ctrl := ke.Mod&key.ModCtrl != 0

	switch {
	case ke.MatchString("backspace"):
		b.deleteText(ke, event.InputDeleteContentBackward, true, b.buf.DeletePrevious)
	case ke.MatchString("delete"):
		b.deleteText(ke, event.InputDeleteContentForward, false, b.buf.DeleteNext)
	case ke.Code == key.KeyLeft:
		b.buf.MoveLeft()
		b.preferLineEnd = b.isMultiline
		b.syncCaretSelection(shift)
		ke.PreventDefault()
	case ke.Code == key.KeyRight:
		b.buf.MoveRight()
		b.preferLineEnd = b.isMultiline
		b.syncCaretSelection(shift)
		ke.PreventDefault()
	case ke.Code == key.KeyUp:
		if b.isMultiline {
			b.moveVertically(-1)
			b.syncCaretSelection(shift)
		}
		ke.PreventDefault()
	case ke.Code == key.KeyDown:
		if b.isMultiline {
			b.moveVertically(1)
			b.syncCaretSelection(shift)
		}
		ke.PreventDefault()
	case ke.Code == key.KeyEnter:
		if b.isMultiline {
			b.insertEdit(event.InputInsertLineBreak, "", "\n")
			ke.PreventDefault()
		}
		// single-line: do not prevent so the engine can handle submit
	case ke.Code == key.KeyHome:
		b.buf.MoveToStart()
		b.syncCaretSelection(shift)
		ke.PreventDefault()
	case ke.Code == key.KeyEnd:
		b.buf.MoveToEnd()
		b.syncCaretSelection(shift)
		ke.PreventDefault()
	case (ke.Code == 'a' || ke.Code == 'A') && ctrl:
		b.selectionStart = 0
		b.selectionEnd = len(b.buf.Value())
		b.buf.SetOffset(b.selectionEnd)
		b.syncCallback()
		ke.PreventDefault()
	case ke.MatchString("ctrl+w"),
		ke.MatchString("alt+backspace"),
		ke.MatchString("ctrl+backspace"),
		ke.MatchString("ctrl+u"):
		b.deleteText(ke, event.InputDeleteWordBackward, true, b.buf.DeleteWordPrevious)
	case ke.MatchString("ctrl+k"),
		ke.MatchString("alt+delete"),
		ke.MatchString("ctrl+delete"):
		b.deleteText(ke, event.InputDeleteWordForward, false, b.buf.DeleteWordNext)
	default:
		// Printable character: insert if non-empty Text field and no ctrl/alt.
		if ke.Text != "" && !ctrl && ke.Mod&key.ModAlt == 0 && ke.Mod&key.ModMeta == 0 {
			if text := b.typedText(ke.Text); text != "" {
				b.insertEdit(event.InputInsertText, text, text)
			}
			ke.PreventDefault()
		}
	}
}

func (b *Controller) syncCaretSelection(extend bool) {
	b.selectionEnd = b.buf.ByteOffset()
	if !extend {
		b.selectionStart = b.selectionEnd
	}
	b.syncCallback()
}

// canDelete reports whether a deletion in the given direction would change the
// buffer: a selection exists, or the caret has content on that side.
func (b *Controller) canDelete(backward bool) bool {
	if b.selectionStart != b.selectionEnd {
		return true
	}
	if backward {
		return b.buf.ByteOffset() > 0
	}

	return b.buf.ByteOffset() < len(b.buf.Value())
}

// insertEdit replaces the selection with text as one insertion edit. data is
// the InputEvent data, which stays empty for line breaks.
func (b *Controller) insertEdit(inputType event.InputType, data, text string) {
	b.edit(inputType, data, func() {
		b.deleteSelection()
		b.buf.Insert(text)
		b.preferLineEnd = b.isMultiline
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.selectionStart
		b.syncCallback()
	})
}

func (b *Controller) deleteText(
	ke *event.KeyEvent,
	inputType event.InputType,
	backward bool,
	deleteAtCursor func(),
) {
	ke.PreventDefault()

	if !b.canDelete(backward) {
		return
	}

	b.edit(inputType, "", func() {
		if !b.deleteSelection() {
			deleteAtCursor()
		}
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.selectionStart
		b.syncCallback()
	})
}

// clipboardHooks adapts a Controller to the host's copy, cut and paste default
// actions. It keeps those entry points off the public widget types.
type clipboardHooks struct {
	control *Controller
}

var _ internaldom.EditableClipboard = (*clipboardHooks)(nil)

// CanEdit reports whether the control is enabled.
func (h *clipboardHooks) CanEdit() bool {
	disableable, ok := h.control.owner.(dom.Disableable)

	return !ok || !disableable.IsDisabled()
}

// CanCopy reports whether an unmasked, non-empty selection exists.
func (h *clipboardHooks) CanCopy() bool {
	return h.control.SelectedText() != ""
}

// SelectedText returns the selected text, or "" for a masked control.
func (h *clipboardHooks) SelectedText() string {
	return h.control.SelectedText()
}

// CutSelection removes the selection through a cancelable edit and returns
// the removed text. A canceled beforeinput leaves the buffer untouched.
func (h *clipboardHooks) CutSelection() string {
	b := h.control
	if !h.CanEdit() || !h.CanCopy() {
		return ""
	}

	cut := b.SelectedText()
	edited := b.edit(event.InputDeleteByCut, "", func() {
		b.buf.DeleteRange(b.selectionStart, b.selectionEnd)
		b.selectionStart = b.buf.ByteOffset()
		b.selectionEnd = b.buf.ByteOffset()
		b.syncCallback()
	})
	if !edited {
		return ""
	}

	return cut
}

// PasteText ends any composition and inserts text through a cancelable edit.
// Line breaks follow the control: a single-line control drops them and a
// multi-line control converts every line ending to "\n".
func (h *clipboardHooks) PasteText(text string) {
	b := h.control
	if !h.CanEdit() {
		return
	}

	b.abortComposition()

	text = b.normalizePaste(text)
	if text == "" {
		return
	}

	b.insertEdit(event.InputInsertFromPaste, text, text)
}

// normalizePaste applies the control's line break rules to pasted text.
func (b *Controller) normalizePaste(text string) string {
	if !b.isMultiline {
		return singleLineBreaks.Replace(text)
	}

	return multiLineBreaks.Replace(text)
}

var (
	singleLineBreaks = strings.NewReplacer("\r", "", "\n", "")
	multiLineBreaks  = strings.NewReplacer("\r\n", "\n", "\r", "\n")
)

func (b *Controller) deleteSelection() bool {
	if b.selectionStart == b.selectionEnd {
		return false
	}
	b.buf.DeleteRange(b.selectionStart, b.selectionEnd)
	return true
}

func (b *Controller) notifySelectionChange() {
	if b.selectionStart == b.lastNotifiedSelStart && b.selectionEnd == b.lastNotifiedSelEnd {
		return
	}
	b.lastNotifiedSelStart = b.selectionStart
	b.lastNotifiedSelEnd = b.selectionEnd
	internaldom.Fire(b.owner, event.NewSelectionChange(b.selectionStart, b.selectionEnd))
}

// UpdateSelectionRange programmatically updates the document's selection
// based on the control's local selectionStart/selectionEnd offsets.
// It maps byte offsets to (Node, runeOffset) pairs within the UA subtree.
func (b *Controller) UpdateSelectionRange() {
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
	}

	doc := b.owner.OwnerDocument()
	if doc != nil && doc.IsElementFocused(b.owner) {
		sel := doc.Selection()
		anchor, start := b.resolveOffset(b.bufferToDisplayOffset(b.selectionStart))
		focus, end := b.resolveOffset(b.bufferToDisplayOffset(b.selectionEnd))
		if err := sel.SetBaseAndExtent(anchor, start, focus, end); err != nil {
			sel.RemoveAllRanges()
		}
	}
	b.notifySelectionChange()
}

type isPlaceholderElement interface {
	IsPlaceholder() bool
}

func (b *Controller) resolveOffset(targetByteOffset int) (dom.Node, int) {
	if b.buf.Value() == "" {
		return b.ContentElement, 0
	}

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
			childIdx++

			continue
		}
		if el, ok := child.(dom.Element); ok && el.TagName() == "br" {
			// Content <br> represents exactly 1 byte (\n).
			// Placeholder <br> is 0 bytes.
			isPlaceholderBr := false
			if p, ok := el.(placeholderBreak); ok {
				isPlaceholderBr = p.IsPlaceholderBr()
			}

			if currByte == targetByteOffset {
				return b.ContentElement, childIdx
			}
			if !isPlaceholderBr {
				currByte++
			}
		}
		childIdx++
	}

	// Fallback to end of ContentElement.
	return b.ContentElement, childIdx
}

func (b *Controller) moveVertically(delta int) {
	layout := b.caretLayout()
	if layout == nil {
		return
	}
	b.CaretPosition()
	pos := geom.Point{X: b.lastKnownCX, Y: b.lastKnownCY}
	offset := layout.MoveCursorVertically(b.ContentElement, b.buf.ByteOffset(), delta, pos)
	b.setLineAffinity(pos.X)
	b.buf.SetOffset(offset)
}

// Buffer returns the underlying editor buffer.
func (b *Controller) Buffer() *Buffer {
	return b.buf
}

// SyncBuffer propagates the current buffer state to the UA text node and marks
// layout dirty. Call this after any direct mutation of Buffer().
func (b *Controller) SyncBuffer() {
	if b.syncCallback != nil {
		b.syncCallback()
	}
}

func (b *Controller) InvalidateCaret() {
	b.lastRenderedVersion = -1
	b.lastSyncedOffset = -1
}
func (b *Controller) RequestCaretScroll() { b.needsScrollIntoView = true }
func (b *Controller) ResetBuffer(value string) {
	if internaldom.CheckPhases {
		internaldom.AssertMutable(b.owner)
	}
	b.preedit = nil
	b.buf = NewBuffer(value)
	b.selectionStart = b.buf.ByteOffset()
	b.selectionEnd = b.selectionStart
	b.InvalidateCaret()
}
func (b *Controller) SetChangeHandler(fn func(string)) { b.onChange = fn }
func (b *Controller) SetDisplayMapping(toDisplay, fromDisplay func(int) int, masked func() bool) {
	b.toDisplayOffsetFn = toDisplay
	b.fromDisplayOffsetFn = fromDisplay
	b.isMaskedFn = masked
}

var _ dom.CaretOwner = (*Controller)(nil)
