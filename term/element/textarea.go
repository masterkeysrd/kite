package element

// TextAreaElement implements a multi-line text-input widget as a UA shadow
// host (ADR-009).
//
// Architecture summary:
//   - The host gets a plain render.Box; the standard IFC handles shaping,
//     wrapping, and clipping.
//   - The UA shadow subtree follows the browser model:
//     ua-textarea-root → ua-div → [text, <br>, text, ..., <br placeholder>?]
//     Each '\n' in the buffer is a content BrElement; a placeholder BrElement
//     (zero bytes) is appended only when the value ends with '\n' or is empty,
//     so the cursor can sit on the trailing empty line.
//   - UA-mandated styles live in IntrinsicStyle(): display:inline-block,
//     overflow-y:scroll, overflow-wrap:break-word.
//   - Cursor positioning, scroll tracking, mouse hit-testing, and keyboard
//     routing are handled by the embedded TextControlBase[TextAreaElement]
//     (ADR-013, TSK-029).
//
// See ADR-009, ADR-010, ADR-013, TSK-025, TSK-029.

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/text"
	"github.com/masterkeysrd/kite/internal/validity"
	"github.com/masterkeysrd/kite/term/style"
)

// TextAreaElement is a multi-line text-input widget with one overridable
// cell of right padding. A full row's caret occupies that cell until the next
// character wraps. At a soft wrap, typing and horizontal arrows use the end
// of the preceding row. A click or vertical move uses its destination row.
// An explicit selection uses the start of the following row.
type TextAreaElement struct {
	initialValue string
	elementBase[TextAreaElement]
	TextControlBase[*TextAreaElement]

	validityState

	name             string
	placeholder      string
	placeholderStyle style.Style
	disabled         bool

	// uaPlaceholder is the element showing the placeholder text.
	// Created lazily when needed.
	uaPlaceholder *uaPlaceholderElement
}

func (txa *TextAreaElement) handleDefaultAction(e dom.Event) {
	if !txa.disabled {
		text.HandleDefaultAction(&txa.Controller, e)
	}
}

// uaTextAreaRoot is the outer UA shadow root element.
// It has Width:Content so it does not stretch to the host's width.
type uaTextAreaRoot struct{ elementStorage }

var defaultUATextAreaRootStyle = style.S().Width(style.Content)

func (r *uaTextAreaRoot) DefaultStyle() style.Style {
	return defaultUATextAreaRootStyle
}
func (r *uaTextAreaRoot) RawStyle() style.Style       { return style.S() }
func (r *uaTextAreaRoot) IntrinsicStyle() style.Style { return style.S() }
func (r *uaTextAreaRoot) IsDirtyStyle() bool {
	return internaldom.AsDirtyElement(r).IsDirtyStyle()
}

// uaTextAreaDiv is the inner UA block element that wraps the text content.
// It has Width:Content so it doesn't stretch to the host's width.
type uaTextAreaDiv struct{ elementStorage }

var defaultUATextAreaDivStyle = style.S().Width(style.Content)

func (d *uaTextAreaDiv) DefaultStyle() style.Style {
	return defaultUATextAreaDivStyle
}
func (d *uaTextAreaDiv) RawStyle() style.Style       { return style.S() }
func (d *uaTextAreaDiv) IntrinsicStyle() style.Style { return style.S() }
func (d *uaTextAreaDiv) IsDirtyStyle() bool {
	if de := internaldom.AsDirtyElement(d); de != nil {
		return de.IsDirtyStyle()
	}
	return false
}

// Compile-time interface assertions.
var (
	_ Element         = (*TextAreaElement)(nil)
	_ dom.FormControl = (*TextAreaElement)(nil)
)

// intrinsicTextAreaStyle is the UA-mandated style for TextAreaElement.
var intrinsicTextAreaStyle = style.S().
	OverflowX(style.OverflowClip).
	OverflowY(style.OverflowAuto).
	OverflowWrap(style.OverflowWrapBreakWord).
	WhiteSpace(style.WhiteSpacePreWrap)

// defaultTextAreaStyle holds the author-overridable defaults for a textarea.
var defaultTextAreaStyle = style.S().
	Display(style.DisplayInlineBlock).
	Cursor(style.Cursor{Shape: style.Some(style.CursorBar), Blink: style.Some(true)}).
	Width(style.Cells(20)).
	Height(style.Cells(5)).
	Padding(0, 1, 0, 0).
	Scrollbar(style.Scrollbar{Y: style.Some(true)})

// NewTextArea creates a new TextAreaElement owned by doc with an optional
// initial value.
func NewTextArea(doc dom.Document, initialValue string) *TextAreaElement {
	buf := text.NewBuffer(initialValue)

	txa := &TextAreaElement{
		initialValue:     initialValue,
		placeholderStyle: style.S().Foreground(DefaultPlaceholderGray),
	}

	// Create the host DOM element.
	el := newStorage(doc, "textarea", txa)
	txa.initBase(
		el,
		txa,
		elementStyles{
			Default:   &defaultTextAreaStyle,
			Intrinsic: &intrinsicTextAreaStyle,
		},
	)

	validity.Bind(&txa.validityState, txa, txa.validityControl)
	validity.Watch(&txa.validityState)

	// Build the UA shadow subtree following the HTML model:
	//   ua-textarea-root → ua-div → [text1, <br>, text2, ..., <br>(trailing)]
	//
	// The ua-div is an unconstrained block that grows to fit content. The host
	// clips vertically (overflow-y: scroll) and the scroll offset pans content.
	uaDiv := &uaTextAreaDiv{}
	uaDiv.elementStorage = internaldom.NewElement(doc, "ua-textarea-div", uaDiv)

	// Initialise the shared text-control base with the ua-div and buffer.
	txa.InitTextControlBase(txa, uaDiv, buf, true /* multi-line */, txa.syncText)
	internaldom.SetDefaultAction(txa, txa.handleDefaultAction)

	uaRoot := &uaTextAreaRoot{}
	uaRoot.elementStorage = internaldom.NewElement(doc, "ua-textarea-root", uaRoot)
	uaRoot.AppendChild(uaDiv)
	internaldom.AttachUARoot(el, uaRoot)

	// Populate the UA subtree with the initial value.
	txa.rebuildUASubtree()

	// Wire up default key bindings and mouse events (via TextControlBase).
	txa.WireTextControlEvents()

	return txa
}

// TextArea creates a new TextAreaElement using the orphan document.
func TextArea(initialValue string) *TextAreaElement {
	return NewTextArea(orphanDocument, initialValue)
}

// Value returns the current text value.
func (txa *TextAreaElement) Value() any {
	return txa.Controller.Buffer().Value()
}

// WithName sets the form control name and returns the TextAreaElement.
func (txa *TextAreaElement) WithName(name string) *TextAreaElement {
	txa.assertMutable()
	txa.name = name
	return txa
}

// WithPlaceholder sets the placeholder text and returns the TextAreaElement.
func (txa *TextAreaElement) WithPlaceholder(p string) *TextAreaElement {
	txa.assertMutable()
	txa.placeholder = p
	txa.syncText()
	return txa
}

// WithPlaceholderStyle sets the style for the placeholder and returns the TextAreaElement.
func (txa *TextAreaElement) WithPlaceholderStyle(s style.Style) *TextAreaElement {
	txa.assertMutable()
	txa.placeholderStyle = style.S().Foreground(DefaultPlaceholderGray).Merge(s)
	if txa.uaPlaceholder != nil {
		txa.uaPlaceholder.Style(txa.placeholderStyle)
	}
	return txa
}

// Name returns the form control name.
func (txa *TextAreaElement) Name() string {
	return txa.name
}

// Text returns the current text value of the textarea.
func (txa *TextAreaElement) Text() string {
	return txa.Controller.Buffer().Value()
}

// TextContent returns the current text value of the textarea, satisfying the dom.Node interface.
func (txa *TextAreaElement) TextContent() string {
	return txa.Controller.Buffer().Value()
}

// OnChange registers a callback invoked with the new text on user-initiated
// buffer edits, never on programmatic SetValue calls.
func (txa *TextAreaElement) OnChange(fn func(string)) *TextAreaElement {
	txa.SetChangeHandler(fn)
	return txa
}

// SetValue replaces the buffer content.
func (txa *TextAreaElement) SetValue(v string) *TextAreaElement {
	txa.assertMutable()
	txa.ResetBuffer(v)
	txa.lastSyncedVersion = -1
	txa.syncText()
	return txa
}

// Buffer returns the underlying text.Buffer.
func (txa *TextAreaElement) Buffer() *text.Buffer {
	return txa.Controller.Buffer()
}

// SyncBuffer propagates the current buffer state to the UA text node.
func (txa *TextAreaElement) SyncBuffer() {
	txa.syncText()
}

// --- dom.Focusable -----------------------------------------------------------

func (txa *TextAreaElement) IsFocusable() bool { return true }
func (txa *TextAreaElement) Focus() {
	txa.assertMutable()
	txa.elementStorage.Focus()
	doc := txa.OwnerDocument()
	if doc != nil && doc.IsElementFocused(txa) {
		txa.RequestCaretScroll()
	}
}
func (txa *TextAreaElement) Blur() {
	txa.elementStorage.Blur()
}

// --- Style resolution overrides ----------------------------------------------

func (txa *TextAreaElement) IntrinsicStyle() style.Style {
	return intrinsicTextAreaStyle
}

// --- internal helpers --------------------------------------------------------

func (txa *TextAreaElement) syncText() {
	txa.RequestCaretScroll()

	// Only rebuild shadow DOM if the content actually changed.
	v := txa.Controller.Buffer().Version()
	if v != txa.lastSyncedVersion {
		txa.rebuildUASubtree()
		txa.lastSyncedVersion = v

		if d := internaldom.AsDirty(txa.ContentElement); d != nil {
			d.MarkNeedsSync()
		}
		if d := internaldom.AsDirty(txa); d != nil {
			d.MarkNeedsSync()
		}
	} else {
		// Just cursor move: only need to repaint to update hardware cursor.
		if d := internaldom.AsDirty(txa); d != nil {
			d.MarkNeedsSync()
		}
	}
	txa.UpdateSelectionRange()
}

// rebuildUASubtree rebuilds the ua-div's children to match the current buffer
// value following the browser's textarea DOM model:
//
//	"abc"    →  text("abc")
//	"abc\n"  →  text("abc") <br> <br id=placeholder>
//	"abc\nX" →  text("abc") <br> text("X")
//	"\n"     →  <br> <br id=placeholder>
//	""       →  <br id=placeholder>
//
// Rules:
//   - Each '\n' in the buffer value produces one content <br>.
//   - A placeholder <br> (zero bytes, no cursor contribution) is appended
//     when and only when the value ends with '\n', OR the value is empty.
//     It ensures the textarea has height for the cursor on the empty last line.
//   - Lines that are empty strings produce no TextNode (only their <br>).
//
// rebuildUASubtree rebuilds the ua-div's children to match the current buffer
// value following the browser's textarea DOM model. It uses an incremental
// strategy, reusing existing children where possible to avoid massive
// destruction and re-allocation on every content change.
func (txa *TextAreaElement) rebuildUASubtree() {
	value := txa.Controller.Buffer().Value()

	doc := txa.OwnerDocument()
	if doc == nil {
		doc = orphanDocument
	}

	var newChildren []dom.Node

	// If empty and placeholder is set, prepend the placeholder element.
	if value == "" && txa.placeholder != "" {
		if txa.uaPlaceholder == nil || txa.uaPlaceholder.TextContent() != txa.placeholder {
			txa.uaPlaceholder = newPlaceholder(doc, txa.placeholder, txa.placeholderStyle)
		}
		newChildren = append(newChildren, txa.uaPlaceholder)
	}

	// Empty buffer: just a placeholder <br> so the textarea has height.
	if value == "" {
		newChildren = append(newChildren, NewPlaceholderBr(doc))
		txa.syncChildren(newChildren)
		return
	}

	// Split by '\n'. Each separator produces a content <br>.
	lines := splitLines(value)
	endsWithNewline := value[len(value)-1] == '\n'

	for i, line := range lines {
		if line != "" {
			newChildren = append(newChildren, doc.CreateTextNode(line))
		}

		isLastSegment := i == len(lines)-1
		if !isLastSegment {
			newChildren = append(newChildren, NewBr(doc))
		} else if endsWithNewline {
			newChildren = append(newChildren, NewPlaceholderBr(doc))
		}
	}

	txa.syncChildren(newChildren)
}

func (txa *TextAreaElement) syncChildren(newChildren []dom.Node) {
	uaDiv := txa.ContentElement

	currentChild := uaDiv.FirstChild()
	for _, newNode := range newChildren {
		if currentChild != nil {
			nextChild := currentChild.NextSibling()
			if !txa.tryUpdateNode(currentChild, newNode) {
				uaDiv.ReplaceChild(newNode, currentChild)
			}
			currentChild = nextChild
		} else {
			uaDiv.AppendChild(newNode)
		}
	}

	// Remove trailing.
	for currentChild != nil {
		nextChild := currentChild.NextSibling()
		uaDiv.RemoveChild(currentChild)
		currentChild = nextChild
	}
}

func (txa *TextAreaElement) tryUpdateNode(existing, newNode dom.Node) bool {
	if existing.Kind() != newNode.Kind() {
		return false
	}
	// Also check if BrElement is placeholder vs content.
	if existing.NodeName() != newNode.NodeName() {
		return false
	}

	// Placeholder element check.
	if e, ok := existing.(*uaPlaceholderElement); ok {
		n, ok := newNode.(*uaPlaceholderElement)
		if !ok {
			return false
		}
		if e.TextContent() != n.TextContent() {
			// Replace text content of placeholder.
			if first := e.FirstChild(); first != nil {
				e.RemoveChild(first)
			}
			e.AppendChild(e.OwnerDocument().CreateTextNode(n.TextContent()))
		}
		return true
	}

	switch e := existing.(type) {
	case dom.TextNode:
		n := newNode.(dom.TextNode)
		if e.Data() != n.Data() {
			e.SetData(n.Data())
		}
		return true
	case dom.Element:
		// If it's a <br>, we must ensure the placeholder status matches.
		if e.TagName() == "br" {
			eb, ok := e.(interface{ IsPlaceholderBr() bool })
			nb, ok2 := newNode.(interface{ IsPlaceholderBr() bool })
			if ok && ok2 {
				return eb.IsPlaceholderBr() == nb.IsPlaceholderBr()
			}
		}
		return true
	}
	return false
}

// splitLines splits s by \n and returns the segments. Unlike strings.Split,
// this function treats a trailing \n as producing one extra empty segment
// (matching the HTML textarea model where "a\n" has two lines: "a" and "").
func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	lines = append(lines, s[start:])
	return lines
}

// OnWheel implements event.Scrollable.
func (txa *TextAreaElement) OnWheel(e *event.WheelEvent) {
	var maxSX, maxSY float32
	hasLayout := false
	if doc := txa.OwnerDocument(); doc != nil {
		if layout := internaldom.GeometryFor(doc); layout != nil {
			maxSX, maxSY = layout.MaxScroll(txa)
			hasLayout = true
		}
	}

	if !hasLayout {
		oldX, oldY := txa.Scroll()
		txa.ScrollBy(e.DeltaX, e.DeltaY)
		newX, newY := txa.Scroll()
		if newX != oldX || newY != oldY {
			e.StopPropagation()
		}
		return
	}

	oldX, oldY := txa.Scroll()
	oldX = max(0, min(oldX, maxSX))
	oldY = max(0, min(oldY, maxSY))

	targetX := oldX + e.DeltaX
	targetY := oldY + e.DeltaY

	newX := max(0, min(targetX, maxSX))
	newY := max(0, min(targetY, maxSY))

	if newX != oldX || newY != oldY {
		txa.ScrollTo(newX, newY)
		e.StopPropagation()
	}
}

func (txa *TextAreaElement) IsDisabled() bool { return txa.disabled }
func (txa *TextAreaElement) SetDisabled(v bool) {
	txa.assertMutable()
	if txa.disabled == v {
		return
	}
	txa.disabled = v
	if d := internaldom.AsDirtyElement(txa.elementStorage); d != nil {
		d.MarkStyleDirty()
	}
}
func (txa *TextAreaElement) Disabled(v bool) *TextAreaElement {
	txa.SetDisabled(v)
	return txa
}
