package element

import (
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/text"
	"github.com/rivo/uniseg"
)

type inputEditing interface {
	MarkedText
	dom.CaretOwner
	event.SelectionProvider
	// SelectionRange returns the current selection endpoints.
	SelectionRange() (int, int)
	// SetSelectionRange sets the current selection endpoints.
	SetSelectionRange(start, end int)
}

var _ inputEditing = (*text.Controller)(nil)

// TextInputElement is a single-line form control with optional password masking.
type TextInputElement struct {
	elementBase[TextInputElement]
	inputEditing
	editor             text.Controller
	content            *BoxElement
	valueNode          dom.TextNode
	name, placeholder  string
	password, disabled bool
}

var (
	_ event.SelectionProvider    = (*TextInputElement)(nil)
	_ event.DefaultActionHandler = (*TextInputElement)(nil)
	_ Element                    = (*TextInputElement)(nil)
	_ dom.Focusable              = (*TextInputElement)(nil)
	_ dom.Disableable            = (*TextInputElement)(nil)
	_ dom.FormControl            = (*TextInputElement)(nil)
	_ dom.CaretOwner             = (*TextInputElement)(nil)
	_ text.Owner                 = (*TextInputElement)(nil)
)

// passwordMask is the placeholder text laid out for each grapheme cluster of a
// password. It only reserves the advance: the painter draws discs over it, so
// the dots do not depend on the font's bullet glyph.
const passwordMask = "•"

// focusColor tints the border and outline of a focused input. The border keeps
// its resting width so focusing never changes the input's size.
var focusColor = uaAccent

var textInputStyles = struct {
	base, focus, intrinsic, content, placeholder style.Style
}{
	base: style.S().
		Display(style.DisplayInlineFlex).
		AlignItems(style.AlignCenter).
		Width(style.Px(180)).
		Padding(6, 8).
		Border(uaControlBorder4).
		Background(uaFieldBg).
		Color(uaFieldText).
		Cursor(style.CursorText).
		Media(uaDarkQuery, style.S().
			Background(uaDarkFieldBg).
			Color(uaDarkFieldText).
			Border(uaDarkControlBorder4).
			Focus(&uaDarkTextInputFocus)),
	focus: style.S().
		Border(style.BorderRounded(1, focusColor, 4)).
		Outline(style.Outline{Width: 1, Color: focusColor}),
	intrinsic: style.S().
		OverflowX(style.OverflowClip).
		OverflowY(style.OverflowClip).
		WhiteSpace(style.WhiteSpacePre),
	content: style.S().
		Width(style.MaxContent).
		Flex(0, 0).
		LineHeight(20).
		MinHeight(style.Px(20)),
	placeholder: uaPlaceholderStyle,
}

// NewTextInput creates a text input in doc, removing carriage returns and newlines from initialValue.
func NewTextInput(doc dom.Document, initialValue string) *TextInputElement {
	initialValue = singleLine(initialValue)
	el := &TextInputElement{}
	focus := textInputStyles.focus
	defaults := textInputStyles.base.Focus(&focus)
	el.initBase(
		doc.CreateElement("text-input", el),
		el,
		elementStyles{
			Default:   new(defaults),
			Intrinsic: &textInputStyles.intrinsic,
		},
	)
	el.SetTabIndex(0)
	content := &BoxElement{}
	el.content = content
	content.initBase(
		doc.CreateElement("ua-input-div", content),
		content,
		elementStyles{Default: &textInputStyles.content},
	)
	el.valueNode = NewTextNode(doc, initialValue)
	content.AppendChild(el.valueNode)
	root := doc.CreateElement("ua-input-root", nil)
	root.AppendChild(content)
	el.AttachUARoot(root)
	el.inputEditing = &el.editor
	el.editor.Init(el, content, text.NewBuffer(initialValue), false, el.syncText)
	el.editor.SetDisplayMapping(el.DisplayOffset, el.bufferOffset, func() bool {
		return el.password
	})
	el.editor.WireTextControlEvents()
	return el
}

// TextInput creates a detached single-line input with the given value.
func TextInput(v string) *TextInputElement {
	return NewTextInput(orphanDocument, v)
}

func (el *TextInputElement) syncText() {
	v := el.editor.Buffer().Value()
	placeholder := v == "" && el.placeholder != ""
	if placeholder != el.content.RawStyle().ColorOpt().IsSet() {
		ink := style.S()
		if placeholder {
			ink = textInputStyles.placeholder
		}
		el.content.Style(ink)
	}
	if placeholder {
		v = el.placeholder
	} else if el.password {
		v = strings.Repeat(passwordMask, uniseg.GraphemeClusterCount(v))
	}
	if el.valueNode.Data() != v {
		el.valueNode.SetData(v)
	}
	el.editor.RequestCaretScroll()
	el.editor.UpdateSelectionRange()
}

// DisplayOffset maps a buffer byte offset to a byte offset in the displayed value.
// In password mode, each complete grapheme cluster maps to one bullet.
func (el *TextInputElement) DisplayOffset(offset int) int {
	if !el.password {
		return offset
	}
	clusters := uniseg.NewGraphemes(el.editor.Buffer().Value())
	n := 0
	for clusters.Next() {
		_, end := clusters.Positions()
		if end > offset {
			break
		}
		n += len(passwordMask)
	}
	return n
}

func (el *TextInputElement) bufferOffset(offset int) int {
	if !el.password {
		return offset
	}
	clusters := uniseg.NewGraphemes(el.editor.Buffer().Value())
	end := 0
	for i := 0; i < offset/len(passwordMask) && clusters.Next(); i++ {
		_, end = clusters.Positions()
	}
	return end
}

// CaretOffset returns the caret's byte offset in the unmasked value.
func (el *TextInputElement) CaretOffset() int {
	return el.editor.Buffer().ByteOffset()
}

// MaskedText reports whether the displayed text is a password mask rather than
// the value or the placeholder.
func (el *TextInputElement) MaskedText() bool {
	return el.password && el.editor.Buffer().Value() != ""
}

// Value returns the input's string value, even when password masking is enabled.
func (el *TextInputElement) Value() any {
	return el.editor.CommittedValue()
}

// Name returns the form control's name.
func (el *TextInputElement) Name() string {
	return el.name
}

// WithName sets the form control's name and returns the input.
func (el *TextInputElement) WithName(v string) *TextInputElement {
	el.assertMutable()
	el.name = v
	return el
}

// IsFocusable reports whether the input is enabled and can receive focus.
func (el *TextInputElement) IsFocusable() bool {
	return !el.disabled
}

// IsDisabled reports whether the input is disabled.
func (el *TextInputElement) IsDisabled() bool {
	return el.disabled
}

// SetDisabled sets whether the input can receive focus and handle editing events.
func (el *TextInputElement) SetDisabled(v bool) {
	el.assertMutable()
	el.disabled = v
	internaldom.AsDirtyElement(el.Element).MarkStyleDirty()
}

// Disabled sets the disabled state and returns the input.
func (el *TextInputElement) Disabled(v bool) *TextInputElement {
	el.SetDisabled(v)
	return el
}

// OnChange sets the callback that receives the updated text after an edit.
func (el *TextInputElement) OnChange(fn func(string)) *TextInputElement {
	el.editor.SetChangeHandler(fn)
	return el
}

// SetValue replaces the input's value, removing carriage returns and newlines.
func (el *TextInputElement) SetValue(v string) *TextInputElement {
	el.assertMutable()
	el.editor.ResetBuffer(singleLine(v))
	el.syncText()
	return el
}

// Password toggles display of one bullet per grapheme cluster without changing the value.
func (el *TextInputElement) Password(v bool) *TextInputElement {
	el.assertMutable()
	el.password = v
	el.syncText()
	return el
}

// Placeholder sets the text displayed when the value is empty.
func (el *TextInputElement) Placeholder(v string) *TextInputElement {
	el.assertMutable()
	el.placeholder = v
	el.syncText()
	return el
}

var lineBreaks = strings.NewReplacer("\r", "", "\n", "")

func singleLine(v string) string {
	return lineBreaks.Replace(v)
}

// HandleDefaultAction handles editing events for an enabled input, stripping line breaks from pasted text.
func (el *TextInputElement) HandleDefaultAction(ev event.Event) {
	if el.disabled {
		return
	}
	if paste, ok := ev.(*event.ClipboardEvent); ok && ev.Type() == event.EventPaste {
		paste.SetText(singleLine(paste.Text()))
	}
	el.editor.HandleDefaultAction(ev)
}
