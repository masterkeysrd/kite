package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// SpanElement is an inline container, like an HTML span.
type SpanElement struct {
	elementBase[SpanElement]
}

var _ Element = (*SpanElement)(nil)

// NewSpan creates a detached inline container in doc with the given children.
func NewSpan(doc dom.Document, children ...any) *SpanElement {
	el := &SpanElement{}
	el.initBase(newStorage(doc, "span", el), el, elementStyles{Default: &displayInlineStyle})
	return el.AddChild(children...)
}

// Span creates a detached inline container with the given children.
func Span(children ...any) *SpanElement {
	return NewSpan(orphanDocument, children...)
}

// BrElement forces a line break inside inline content, like an HTML br. It has
// no children and is never focusable.
//
// The inline layout detects a BrElement through [BrElement.IsBr] and ends the
// line there. A placeholder break ([NewPlaceholderBr]) only gives an empty
// trailing line its height and contributes no text, which is how a textarea
// keeps room for the caret after a final newline.
type BrElement struct {
	elementBase[BrElement]
	placeholder bool
}

var _ Element = (*BrElement)(nil)

var intrinsicBrStyle = style.S().Display(style.DisplayInline)

// NewBr creates a detached line break in doc.
func NewBr(doc dom.Document) *BrElement {
	br := &BrElement{}
	br.initBase(newStorage(doc, "br", br), br, elementStyles{Intrinsic: &intrinsicBrStyle})
	return br
}

// NewPlaceholderBr creates a trailing break that adds an empty line without
// standing for a newline in any text.
func NewPlaceholderBr(doc dom.Document) *BrElement {
	br := &BrElement{placeholder: true}
	br.initBase(newStorage(doc, "br", br), br, elementStyles{Intrinsic: &intrinsicBrStyle})
	return br
}

// Br creates a detached line break.
func Br() *BrElement {
	return NewBr(orphanDocument)
}

// IsBr reports whether this break stands for a newline. Placeholder breaks do not.
func (b *BrElement) IsBr() bool { return !b.placeholder }

// IsPlaceholderBr reports whether this break only reserves an empty line.
func (b *BrElement) IsPlaceholderBr() bool { return b.placeholder }

// IsFocusable returns false: a line break is never a focus target.
func (b *BrElement) IsFocusable() bool { return false }

// LabelElement captions a form control. Clicking the label focuses the control
// and, for buttons, checkboxes and radios, activates it. The control is either
// the one the label wraps or the one named by [LabelElement.For].
type LabelElement struct {
	elementBase[LabelElement]
	forID      string
	activating bool
}

var _ Element = (*LabelElement)(nil)
var _ dom.Label = (*LabelElement)(nil)

// LabeledControl exposes the associated control to the logical DOM.
func (l *LabelElement) LabeledControl() dom.Element { return l.Control() }

// NewLabel creates a detached label in doc with the given children.
func NewLabel(doc dom.Document, children ...any) *LabelElement {
	l := &LabelElement{}
	l.initBase(newStorage(doc, "label", l), l, elementStyles{Default: &displayInlineStyle})
	processChildren(l, children)
	l.OnEvent(event.EventMouseDown, l.handleMouseDown)
	internaldom.SetActivation(l, l.handleClick)
	return l
}

// Label creates a detached label with the given children.
func Label(children ...any) *LabelElement {
	return NewLabel(orphanDocument, children...)
}

// For associates the label with the control whose ID is id and returns the label.
func (l *LabelElement) For(id string) *LabelElement {
	l.SetFor(id)
	return l
}

// SetFor sets the ID of the control this label captions.
func (l *LabelElement) SetFor(id string) {
	l.assertMutable()
	l.forID = id
}

// ForID returns the explicit control ID, or "" when the label wraps its control.
func (l *LabelElement) ForID() string { return l.forID }

func labelable(n dom.Node) Element {
	if n != nil {
		el, _ := n.(Element)
		switch el.(type) {
		case *ButtonElement, *CheckboxElement, *RadioElement, *TextInputElement,
			*TextAreaElement, *SelectElement:
			return el
		}
	}
	return nil
}

func firstLabelable(n dom.Node) Element {
	for child := range n.ChildNodes() {
		if el := labelable(child); el != nil {
			return el
		}
		if el := firstLabelable(child); el != nil {
			return el
		}
	}
	return nil
}

// Control returns the control the label captions, or nil when there is none.
func (l *LabelElement) Control() Element {
	if l.forID == "" {
		return firstLabelable(l)
	}
	if doc := l.OwnerDocument(); doc != nil {
		return labelable(doc.GetElementByID(l.forID))
	}
	return nil
}

// controlForEvent returns the control a click on e's target should activate. It
// returns nil when the click landed on a control inside the label, or inside a
// nested label, which handle the click themselves.
func (l *LabelElement) controlForEvent(e event.Event) Element {
	n, _ := e.Target().(dom.Node)
	for ; n != nil && n != l; n = n.Parent() {
		if labelable(n) != nil {
			return nil
		}
		if _, nested := n.(*LabelElement); nested {
			return nil
		}
	}
	return l.Control()
}

func (l *LabelElement) handleMouseDown(e event.Event) {
	me, ok := e.(*event.MouseEvent)
	if !ok || me.Button != event.ButtonLeft || l.controlForEvent(e) == nil {
		return
	}
	e.PreventDefault()
	if doc := l.OwnerDocument(); doc != nil {
		doc.Selection().RemoveAllRanges()
	}
}

func (l *LabelElement) handleClick(e event.Event) {
	me, ok := e.(*event.MouseEvent)
	if !ok || l.activating || (me.Button != event.ButtonLeft && me.Button != event.ButtonNone) {
		return
	}
	ctrl := l.controlForEvent(e)
	if ctrl == nil {
		return
	}
	if dis, ok := ctrl.(dom.Disableable); ok && dis.IsDisabled() {
		return
	}
	if radio, ok := ctrl.(*RadioElement); ok {
		if group := radio.findGroup(); group != nil && group.IsDisabled() {
			return
		}
	}
	l.activating = true
	defer func() { l.activating = false }()
	ctrl.Focus()
	switch ctrl.(type) {
	case *CheckboxElement, *RadioElement, *ButtonElement:
		click := event.NewMouseEvent(event.EventClick, me.Screen, event.ButtonLeft, me.Mods)
		ctrl.(eventFirer).fire(click)
	}
}
