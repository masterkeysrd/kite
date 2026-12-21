package element

import (
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/text"
	"github.com/masterkeysrd/kite/internal/validity"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/rivo/uniseg"
)

// DefaultPasswordMask is the default masking glyph used when password mode is
// enabled without an explicit custom mask rune.
const DefaultPasswordMask = '•'

func (inp *InputElement) handleDefaultAction(e dom.Event) {
	if !inp.disabled {
		text.HandleDefaultAction(&inp.Controller, e)
	}
}

// uaInputDiv is the inner UA block element inside the Input host's shadow
// subtree. It has Width:MaxContent so the block algorithm does not constrain
// it to the available width; the host's overflow:clip boundary and scroll
// offset control what is visible.
type uaInputDiv struct{ elementStorage }

var defaultUAInputDivStyle = style.S().
	MinWidth(style.Cells(1)).
	Width(style.MaxContent)

// DefaultStyle returns Width:MaxContent so the div grows to accommodate its
// text content rather than stretching to the host's available width.
func (d *uaInputDiv) DefaultStyle() style.Style {
	return defaultUAInputDivStyle
}

func (d *uaInputDiv) RawStyle() style.Style       { return style.S() }
func (d *uaInputDiv) IntrinsicStyle() style.Style { return style.S() }
func (d *uaInputDiv) IsDirtyStyle() bool {
	if de := internaldom.AsDirtyElement(d); de != nil {
		return de.IsDirtyStyle()
	}
	return false
}

// InputElement is a single-line text-input widget implemented as a UA shadow
// host (ADR-009).
//
// Architecture summary:
//   - The host gets a plain render.Box; the standard IFC shapes the text.
//   - The control's private subtree has the structure
//     ua-input-root → ua-input-div → TextNode. The div is an unconstrained
//     block that grows as the user types; the host clips it via overflow:clip
//     and translates it via ScrollTo/ScrollBy.
//   - UA-mandated styles live in IntrinsicStyle(): display:inline-block,
//     overflow-x:clip, overflow-y:clip, white-space:nowrap.
//   - Cursor positioning uses cursor.FromTextFragment on the inner div's
//     fragment, whose direct children are the IFC line-boxes.
//   - Common text-editing mechanics (CaretPosition, ScrollCursorIntoView,
//     handleMouseDown, handleKeyDown) are implemented by the embedded
//     TextControlBase[InputElement]. See ADR-013, TSK-029.
//
// See ADR-009, ADR-010, ADR-013, TSK-024, TSK-029.
type InputElement struct {
	initialValue string
	elementBase[InputElement]
	TextControlBase[*InputElement]

	// uaText is the single UA-internal text node whose Data() mirrors buf.Value().
	// It is never nil after construction.
	uaText dom.TextNode

	// uaDiv is the inner UA block element (ua-input-div) that wraps uaText.
	// Its render object's fragment has the IFC line-boxes as direct children,
	// making it the correct root for cursor.FromTextFragment and
	// scroll-offset calculations.
	//
	// This field is also stored in TextControlBase.ContentElement (as dom.Element) for
	// the shared geometry math; we keep a typed copy here for syncText.
	uaInputDivEl *uaInputDiv

	validityState

	name             string
	placeholder      string
	placeholderStyle style.Style
	disabled         bool
	mask             rune
	password         bool
	lastSyncedMask   rune

	// uaPlaceholder is the element showing the placeholder text.
	// Created lazily when needed.
	uaPlaceholder *uaPlaceholderElement
}

// Compile-time interface assertions.
var (
	_ Element         = (*InputElement)(nil)
	_ dom.FormControl = (*InputElement)(nil)
)

// intrinsicInputStyle is the UA-mandated style shared by all InputElement
// instances. Set once at package init; never mutated.
var intrinsicInputStyle = style.S().
	OverflowX(style.OverflowClip).
	OverflowY(style.OverflowClip).
	WhiteSpace(style.WhiteSpacePre)

// defaultInputStyle holds the author-overridable defaults for an input.
// Height is intentionally absent: the block algorithm naturally produces
// border.Top + 1 content row + border.Bottom, which is the correct
// terminal height for a single-line bordered field. Hard-coding Height(1)
// would cap the outer box at 1 cell and crush the border rows.
var defaultInputStyle = style.S().
	Display(style.DisplayInlineBlock).
	Cursor(style.Cursor{Shape: style.Some(style.CursorBar), Blink: style.Some(true)}).
	Width(style.Cells(20)).
	Padding(0)

// NewInput creates a new InputElement owned by doc with an optional initial
// value.
func NewInput(doc dom.Document, initialValue string) *InputElement {
	buf := text.NewBuffer(initialValue)

	// Create the UA text node with the initial buffer value.
	uaText := doc.CreateTextNode(buf.Value())

	// Create the inner UA div that wraps the text node. This div is an
	// unconstrained block container: it grows as the user types while the
	// host clips it via overflow:clip. Its render object fragment has the
	// IFC line-boxes as direct children, making it the correct root for
	// cursor.FromTextFragment and scroll-offset calculations.
	//
	// The *uaInputDiv wrapper is stored directly as the DOM child (not the
	// underlying raw element) so that the engine's createRenderObject sets
	// logicalNode = *uaInputDiv, enabling BaseRender.DefaultStyle() to pick
	// up the Width:MaxContent override via duck-typing.
	uaInnerDiv := &uaInputDiv{}
	uaInnerDiv.elementStorage = internaldom.NewElement(doc, "ua-input-div", uaInnerDiv)
	uaInnerDiv.AppendChild(uaText)

	inp := &InputElement{
		initialValue:     initialValue,
		uaText:           uaText,
		uaInputDivEl:     uaInnerDiv,
		placeholderStyle: style.S().Foreground(DefaultPlaceholderGray),
	}

	el := newStorage(doc, "input", inp)

	inp.initBase(
		el,
		inp,
		elementStyles{Default: &defaultInputStyle, Intrinsic: &intrinsicInputStyle},
	)

	validity.Bind(&inp.validityState, inp, inp.validityControl)
	validity.Watch(&inp.validityState)

	// Initialise the shared text-control base.
	inp.InitTextControlBase(inp, uaInnerDiv, buf, false /* single-line */, inp.syncText)
	internaldom.SetDefaultAction(inp, inp.handleDefaultAction)
	inp.SetDisplayMapping(inp.realToDisplayOffset, inp.displayToRealOffset, inp.isMasked)

	// Attach the UA shadow subtree.
	//
	// Structure: ua-input-root → ua-input-div → TextNode.
	//
	// LayoutChildren(host) yields ua-input-root.ChildNodes() = [ua-input-div],
	// so the host's block algorithm sees ua-input-div as its sole block child.
	// The ua-input-div then contains the TextNode, which the IFC shapes into
	// line-boxes. The host clips the ua-input-div at its border+padding boundary
	// and uses its scroll offset to pan the content.
	uaRoot := doc.CreateElement("ua-input-root")
	uaRoot.AppendChild(uaInnerDiv) // the *uaInputDiv is the DOM tree node
	internaldom.AttachUARoot(el, uaRoot)

	// Wire up default key bindings and mouse events (via TextControlBase).
	inp.WireTextControlEvents()

	return inp
}

// Input creates a new InputElement with the given initial value using the
// orphan document (for use in declarative tree construction).
func Input(initialValue string) *InputElement {
	return NewInput(orphanDocument, initialValue)
}

// Value returns the current text value of the input.
func (inp *InputElement) Value() any {
	return inp.Controller.Buffer().Value()
}

// WithName sets the form control name and returns the InputElement.
func (inp *InputElement) WithName(name string) *InputElement {
	inp.assertMutable()
	inp.name = name
	return inp
}

// WithPlaceholder sets the placeholder text and returns the InputElement.
func (inp *InputElement) WithPlaceholder(p string) *InputElement {
	inp.assertMutable()
	inp.placeholder = p
	inp.syncText()
	return inp
}

// WithPlaceholderStyle sets the style for the placeholder and returns the InputElement.
func (inp *InputElement) WithPlaceholderStyle(s style.Style) *InputElement {
	inp.assertMutable()
	inp.placeholderStyle = style.S().Foreground(DefaultPlaceholderGray).Merge(s)
	if inp.uaPlaceholder != nil {
		inp.uaPlaceholder.Style(inp.placeholderStyle)
	}
	return inp
}

// WithMask sets a custom mask rune used to obscure displayed input text and
// returns the InputElement. Passing 0 clears the custom mask rune.
func (inp *InputElement) WithMask(r rune) *InputElement {
	inp.assertMutable()
	if r < 0 || !utf8.ValidRune(r) {
		r = 0
	}
	prev := inp.effectiveMask()
	inp.mask = r
	if inp.effectiveMask() != prev {
		inp.InvalidateCaret()
		inp.syncText()
	}
	return inp
}

// Mask returns the active mask rune, or 0 if masking is disabled.
// When password mode is enabled without a custom mask rune, it returns
// DefaultPasswordMask ('•').
func (inp *InputElement) Mask() rune {
	return inp.effectiveMask()
}

// WithPassword enables or disables password display mode and returns the
// InputElement. When enabled without an explicit mask rune, DefaultPasswordMask
// ('•') is used to obscure displayed text.
func (inp *InputElement) WithPassword(enabled bool) *InputElement {
	inp.assertMutable()
	prev := inp.effectiveMask()
	inp.password = enabled
	if inp.effectiveMask() != prev {
		inp.InvalidateCaret()
		inp.syncText()
	}
	return inp
}

// Password reports whether password display mode is enabled.
func (inp *InputElement) Password() bool {
	return inp.password
}

// Name returns the form control name.
func (inp *InputElement) Name() string {
	return inp.name
}

// Text returns the current text value of the input.
func (inp *InputElement) Text() string {
	return inp.Controller.Buffer().Value()
}

// TextContent returns the current text value of the input, satisfying the dom.Node interface.
func (inp *InputElement) TextContent() string {
	return inp.Controller.Buffer().Value()
}

// OnChange registers a callback invoked with the new text on user-initiated
// buffer edits, never on programmatic SetValue calls.
func (inp *InputElement) OnChange(fn func(string)) *InputElement {
	inp.SetChangeHandler(fn)
	return inp
}

// SetValue replaces the buffer content with v, repositioning the cursor to
// the end of the new value.
func (inp *InputElement) SetValue(v string) *InputElement {
	inp.assertMutable()
	inp.ResetBuffer(v)
	inp.lastSyncedVersion = -1
	inp.syncText()
	return inp
}

// Buffer returns the underlying text.Buffer for direct manipulation.
// After any direct mutation, callers must call SyncBuffer() to propagate the
// change to the UA text node and the render tree.
func (inp *InputElement) Buffer() *text.Buffer {
	return inp.Controller.Buffer()
}

// SyncBuffer propagates the current buffer state to the UA text node and
// marks layout dirty. Call this after any direct mutation of Buffer().
func (inp *InputElement) SyncBuffer() {
	inp.syncText()
}

// --- dom.Focusable -----------------------------------------------------------

// IsFocusable always returns true for input elements.
func (inp *InputElement) IsFocusable() bool { return true }

// Focus programmatically moves focus to the input element.
func (inp *InputElement) Focus() {
	inp.assertMutable()
	inp.elementStorage.Focus()
	doc := inp.OwnerDocument()
	if doc != nil && doc.IsElementFocused(inp) {
		inp.RequestCaretScroll()
	}
}

// Blur programmatically removes focus from the input element.
func (inp *InputElement) Blur() {
	inp.elementStorage.Blur()
}

// syncText updates the UA text node to mirror the current buffer value and
// marks the render object dirty for layout and paint.
func (inp *InputElement) syncText() {
	inp.RequestCaretScroll()

	val := inp.Controller.Buffer().Value()
	effMask := inp.effectiveMask()

	// Only rebuild shadow DOM if the content or active mask actually changed.
	v := inp.Controller.Buffer().Version()
	if v != inp.lastSyncedVersion || effMask != inp.lastSyncedMask {
		inp.uaText.SetData(maskString(val, effMask))
		inp.lastSyncedVersion = v
		inp.lastSyncedMask = effMask

		if d := internaldom.AsDirty(inp.uaInputDivEl); d != nil {
			d.MarkNeedsSync()
		}
		if d := internaldom.AsDirty(inp); d != nil {
			d.MarkNeedsSync()
		}
	} else {
		// Just cursor move: only need to repaint to update hardware cursor.
		if d := internaldom.AsDirty(inp); d != nil {
			d.MarkNeedsSync()
		}
	}

	// Update placeholder visibility.
	if val == "" && inp.placeholder != "" {
		inp.refreshPlaceholder()
		if inp.uaPlaceholder.Parent() == nil {
			inp.uaInputDivEl.InsertBefore(inp.uaPlaceholder, inp.uaText)
		}
	} else if inp.uaPlaceholder != nil && inp.uaPlaceholder.Parent() != nil {
		inp.uaInputDivEl.RemoveChild(inp.uaPlaceholder)
	}

	inp.UpdateSelectionRange()
}

// OnWheel implements event.Scrollable. Input disables wheel scrolling.
func (inp *InputElement) OnWheel(e *event.WheelEvent) {}

func (inp *InputElement) IsDisabled() bool { return inp.disabled }
func (inp *InputElement) SetDisabled(v bool) {
	inp.assertMutable()
	if inp.disabled == v {
		return
	}
	inp.disabled = v
	if d := internaldom.AsDirtyElement(inp.elementStorage); d != nil {
		d.MarkStyleDirty()
	}
}
func (inp *InputElement) Disabled(v bool) *InputElement {
	inp.SetDisabled(v)
	return inp
}

func (inp *InputElement) effectiveMask() rune {
	if inp.mask != 0 {
		return inp.mask
	}
	if inp.password {
		return DefaultPasswordMask
	}
	return 0
}

func (inp *InputElement) isMasked() bool {
	return inp.effectiveMask() != 0
}

func (inp *InputElement) realToDisplayOffset(realOffset int) int {
	return realToDisplayByteOffset(inp.Controller.Buffer().Value(), inp.effectiveMask(), realOffset)
}

func (inp *InputElement) displayToRealOffset(displayOffset int) int {
	return displayToRealByteOffset(inp.Controller.Buffer().Value(), inp.effectiveMask(), displayOffset)
}

func maskString(realText string, maskRune rune) string {
	if maskRune == 0 || realText == "" {
		return realText
	}
	return strings.Repeat(string(maskRune), uniseg.GraphemeClusterCount(realText))
}

func realToDisplayByteOffset(realText string, maskRune rune, realOffset int) int {
	if realOffset <= 0 {
		return 0
	}
	if maskRune == 0 {
		if realOffset > len(realText) {
			return len(realText)
		}
		return realOffset
	}
	maskLen := utf8.RuneLen(maskRune)
	if maskLen <= 0 {
		return 0
	}

	remaining := realText
	state := -1
	realPos := 0
	dispPos := 0
	for len(remaining) > 0 {
		var cluster string
		cluster, remaining, _, state = uniseg.FirstGraphemeClusterInString(remaining, state)
		if realOffset <= realPos {
			return dispPos
		}
		clusterLen := len(cluster)
		if realOffset < realPos+clusterLen {
			return dispPos
		}
		realPos += clusterLen
		dispPos += maskLen
	}
	return dispPos
}

func displayToRealByteOffset(realText string, maskRune rune, dispOffset int) int {
	if dispOffset <= 0 {
		return 0
	}
	if maskRune == 0 {
		if dispOffset > len(realText) {
			return len(realText)
		}
		return dispOffset
	}
	maskLen := utf8.RuneLen(maskRune)
	if maskLen <= 0 {
		return 0
	}

	remaining := realText
	state := -1
	realPos := 0
	dispPos := 0
	for len(remaining) > 0 {
		var cluster string
		cluster, remaining, _, state = uniseg.FirstGraphemeClusterInString(remaining, state)
		if dispOffset <= dispPos {
			return realPos
		}
		if dispOffset < dispPos+maskLen {
			return realPos
		}
		realPos += len(cluster)
		dispPos += maskLen
	}
	return len(realText)
}

func (inp *InputElement) refreshPlaceholder() {
	if inp.uaPlaceholder == nil || inp.uaPlaceholder.TextContent() != inp.placeholder {
		// Remove the old placeholder from the DOM before replacing it,
		// otherwise both old and new elements remain in the tree and the
		// placeholder text appears duplicated.
		if inp.uaPlaceholder != nil && inp.uaPlaceholder.Parent() != nil {
			inp.uaInputDivEl.RemoveChild(inp.uaPlaceholder)
		}
		doc := inp.OwnerDocument()
		if doc == nil {
			doc = orphanDocument
		}
		inp.uaPlaceholder = newPlaceholder(doc, inp.placeholder, inp.placeholderStyle)
	}
}
