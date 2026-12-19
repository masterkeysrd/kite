package element

import (
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/text"
)

// TextAreaElement is a multi-line text field.
//
// The displayed text lives in a UA subtree, hidden from the public traversal
// APIs, that follows the browser's textarea model: each newline in the value is
// a content [BrElement] between text nodes, and a placeholder break (which
// stands for no text) follows a value that is empty or ends with a newline, so
// the caret has an empty last line to sit on.
type TextAreaElement struct {
	elementBase[TextAreaElement]
	inputEditing
	editor      text.Controller
	content     *BoxElement
	placeholder string
	name        string
	disabled    bool
	synced      int64
}

var (
	_ event.SelectionProvider    = (*TextAreaElement)(nil)
	_ event.DefaultActionHandler = (*TextAreaElement)(nil)
	_ Element                    = (*TextAreaElement)(nil)
	_ dom.Focusable              = (*TextAreaElement)(nil)
	_ dom.Disableable            = (*TextAreaElement)(nil)
	_ dom.FormControl            = (*TextAreaElement)(nil)
	_ dom.CaretOwner             = (*TextAreaElement)(nil)
	_ text.Owner                 = (*TextAreaElement)(nil)
)

var textAreaStyles = struct {
	base, intrinsic, content, placeholder style.Style
}{
	base: style.S().
		Display(style.DisplayInlineBlock).
		Width(style.Px(280)).
		Height(style.Px(96)).
		Padding(6, 8).
		Border(uaControlBorder4).
		Background(uaFieldBg).
		Color(uaFieldText).
		LineHeight(20).
		Cursor(style.CursorText).
		Media(uaDarkQuery, style.S().
			Background(uaDarkFieldBg).
			Color(uaDarkFieldText).
			Border(uaDarkControlBorder4).
			Focus(&uaDarkTextInputFocus)),
	intrinsic: style.S().
		OverflowX(style.OverflowClip).
		OverflowY(style.OverflowAuto).
		OverflowWrap(style.OverflowWrapBreakWord).
		WhiteSpace(style.WhiteSpacePreWrap),
	content:     style.Style{},
	placeholder: uaPlaceholderStyle.Display(style.DisplayInline),
}

// textInputFocus is the focus style shared by the text controls: the border
// keeps its resting width, so focusing never resizes the control.
var textInputFocus = style.S().
	Border(style.BorderRounded(1, focusColor, 4)).
	Outline(style.Outline{Width: 1, Color: focusColor})

// placeholderElement is the UA element that shows a textarea's placeholder. The
// text controller skips it when it maps byte offsets to DOM positions.
type placeholderElement struct {
	elementBase[placeholderElement]
}

func (p *placeholderElement) IsPlaceholder() bool { return true }

// NewTextArea creates a detached multi-line field in doc with the given value.
func NewTextArea(doc dom.Document, initialValue string) *TextAreaElement {
	initialValue = normalizeNewlines(initialValue)
	el := &TextAreaElement{synced: -1}
	focus := textInputFocus
	el.initBase(
		doc.CreateElement("textarea", el),
		el,
		elementStyles{
			Default:   new(textAreaStyles.base.Focus(&focus)),
			Intrinsic: &textAreaStyles.intrinsic,
		},
	)
	el.SetTabIndex(0)
	el.content = newUABox(doc, "ua-textarea-div", textAreaStyles.content)
	root := doc.CreateElement("ua-textarea-root", nil)
	root.AppendChild(el.content)
	el.AttachUARoot(root)
	el.inputEditing = &el.editor
	el.editor.Init(el, el.content, text.NewBuffer(initialValue), true, el.syncText)
	el.rebuild()
	el.synced = el.editor.Buffer().Version()
	el.editor.WireTextControlEvents()
	return el
}

// TextArea creates a detached multi-line field with the given value.
func TextArea(v string) *TextAreaElement {
	return NewTextArea(orphanDocument, v)
}

func normalizeNewlines(v string) string {
	return strings.ReplaceAll(strings.ReplaceAll(v, "\r\n", "\n"), "\r", "\n")
}

// Value returns the text, with "\n" between lines.
func (el *TextAreaElement) Value() any { return el.editor.CommittedValue() }

// Name returns the form control name.
func (el *TextAreaElement) Name() string { return el.name }

// WithName sets the form control name and returns the field.
func (el *TextAreaElement) WithName(v string) *TextAreaElement {
	el.assertMutable()
	el.name = v
	return el
}

// SetValue replaces the text and returns the field. Line endings become "\n".
func (el *TextAreaElement) SetValue(v string) *TextAreaElement {
	el.assertMutable()
	el.editor.ResetBuffer(normalizeNewlines(v))
	el.synced = -1
	el.syncText()
	return el
}

// Placeholder sets the hint shown while the field is empty and returns the field.
func (el *TextAreaElement) Placeholder(v string) *TextAreaElement {
	el.assertMutable()
	el.placeholder = v
	el.synced = -1
	el.syncText()
	return el
}

// OnChange sets the callback that receives the updated text after an edit.
func (el *TextAreaElement) OnChange(fn func(string)) *TextAreaElement {
	el.editor.SetChangeHandler(fn)
	return el
}

// CaretOffset returns the caret's byte offset in the value.
func (el *TextAreaElement) CaretOffset() int { return el.editor.Buffer().ByteOffset() }

// DisplayOffset returns offset: the displayed text is the value itself.
func (el *TextAreaElement) DisplayOffset(offset int) int { return offset }

// MaskedText returns false: a textarea never masks its text.
func (el *TextAreaElement) MaskedText() bool { return false }

// IsFocusable reports whether the field is enabled and can receive focus.
func (el *TextAreaElement) IsFocusable() bool { return !el.disabled }

// IsDisabled reports whether the field is disabled.
func (el *TextAreaElement) IsDisabled() bool { return el.disabled }

// SetDisabled sets whether the field can receive focus and handle editing events.
func (el *TextAreaElement) SetDisabled(v bool) {
	el.assertMutable()
	el.disabled = v
	markDirty(el.Element)
}

// Disabled sets the disabled state and returns the field.
func (el *TextAreaElement) Disabled(v bool) *TextAreaElement {
	el.SetDisabled(v)
	return el
}

// HandleDefaultAction handles editing events for an enabled field.
func (el *TextAreaElement) HandleDefaultAction(ev event.Event) {
	if el.disabled {
		return
	}
	if paste, ok := ev.(*event.ClipboardEvent); ok && ev.Type() == event.EventPaste {
		paste.SetText(normalizeNewlines(paste.Text()))
	}
	el.editor.HandleDefaultAction(ev)
}

func (el *TextAreaElement) syncText() {
	if version := el.editor.Buffer().Version(); version != el.synced {
		el.rebuild()
		el.synced = version
		if d := internaldom.AsDirty(el.content); d != nil {
			d.MarkNeedsSync()
		}
	}
	if d := internaldom.AsDirty(el); d != nil {
		d.MarkNeedsSync()
	}
	el.editor.RequestCaretScroll()
	el.editor.UpdateSelectionRange()
}

type uaPart struct {
	kind uaKind
	text string
}

type uaKind uint8

const (
	uaText uaKind = iota
	uaBreak
	uaPlaceholderBreak
	uaPlaceholderText
)

// parts describes the UA children for the current value.
func (el *TextAreaElement) parts() []uaPart {
	value := el.editor.Buffer().Value()
	if value == "" {
		parts := make([]uaPart, 0, 2)
		if el.placeholder != "" {
			parts = append(parts, uaPart{uaPlaceholderText, el.placeholder})
		}
		return append(parts, uaPart{kind: uaPlaceholderBreak})
	}
	lines := strings.Split(value, "\n")
	parts := make([]uaPart, 0, 2*len(lines))
	for i, line := range lines {
		if line != "" {
			parts = append(parts, uaPart{uaText, line})
		}
		if i < len(lines)-1 {
			parts = append(parts, uaPart{kind: uaBreak})
		} else if strings.HasSuffix(value, "\n") {
			parts = append(parts, uaPart{kind: uaPlaceholderBreak})
		}
	}
	return parts
}

func (el *TextAreaElement) build(doc dom.Document, part uaPart) dom.Node {
	switch part.kind {
	case uaBreak:
		return NewBr(doc)
	case uaPlaceholderBreak:
		return NewPlaceholderBr(doc)
	case uaPlaceholderText:
		p := &placeholderElement{}
		p.initBase(
			doc.CreateElement("ua-placeholder", p),
			p,
			elementStyles{Default: &displayInlineStyle},
		)
		p.Style(textAreaStyles.placeholder)
		p.AppendChild(doc.CreateTextNode(part.text, nil))
		return p
	default:
		return doc.CreateTextNode(part.text, nil)
	}
}

// matches reports whether node already shows part, updating text in place.
func (el *TextAreaElement) matches(node dom.Node, part uaPart) bool {
	switch part.kind {
	case uaText:
		t, ok := node.(dom.TextNode)
		if ok && t.Data() != part.text {
			t.SetData(part.text)
		}
		return ok
	case uaBreak:
		br, ok := node.(*BrElement)
		return ok && !br.placeholder
	case uaPlaceholderBreak:
		br, ok := node.(*BrElement)
		return ok && br.placeholder
	default:
		p, ok := node.(*placeholderElement)
		return ok && p.TextContent() == part.text
	}
}

// rebuild brings the UA children in line with the value, keeping the nodes that
// already match so typing does not recreate the whole subtree.
func (el *TextAreaElement) rebuild() {
	doc := el.OwnerDocument()
	if doc == nil {
		doc = orphanDocument
	}
	current := el.content.FirstChild()
	for _, part := range el.parts() {
		if current != nil {
			next := current.NextSibling()
			if !el.matches(current, part) {
				el.content.ReplaceChild(el.build(doc, part), current)
			}
			current = next
			continue
		}
		el.content.AppendChild(el.build(doc, part))
	}
	for current != nil {
		next := current.NextSibling()
		el.content.RemoveChild(current)
		current = next
	}
}
