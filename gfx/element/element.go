package element

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Element is a GFX DOM element with styling, events, and accessibility attributes.
type Element interface {
	dom.Element
	style.StyledElement

	// SetStyle replaces the element's author style.
	SetStyle(s style.Style)
	// IsHidden reports whether the element's hidden flag is set.
	IsHidden() bool
	// SetHidden sets the element's hidden flag.
	SetHidden(v bool)

	// Role returns the role attribute, or an empty string if unset.
	Role() string
	// SetRole sets the role attribute.
	SetRole(string)
	// AccessibleLabel returns the aria-label attribute, or an empty string if unset.
	AccessibleLabel() string
	// SetAccessibleLabel sets the aria-label attribute.
	SetAccessibleLabel(string)
}

// elementStorage keeps the embedded field private so programs cannot read or replace it.
type elementStorage = internaldom.ElementStorage

type elementBase[Self any] struct {
	self *Self
	elementStorage

	rawStyle style.Style

	// animHead is the head of the singly-linked list of running animation
	// layers in creation order. It is nil while nothing animates.
	animHead *animLayer

	// defaultStyle and intrinsicStyle point at styles shared by every element
	// of the type, or at a copy owned by this element. The pointees are never
	// mutated; nil means an empty style.
	defaultStyle   *style.Style
	intrinsicStyle *style.Style

	hidden bool
}

type elementStyles struct {
	Default   *style.Style
	Intrinsic *style.Style
}

type eventFirer interface {
	fire(event.Event) bool
}

func (b *elementBase[Self]) fire(ev event.Event) bool {
	return internaldom.Fire(internaldom.Identity(b.elementStorage), ev)
}

func (b *elementBase[Self]) assertMutable() {
	if internaldom.CheckPhases {
		internaldom.AssertMutable(b.elementStorage)
	}
}

// RawStyle returns the element's author style before the cascade is applied,
// overlaid with the output of running animations.
func (b *elementBase[Self]) RawStyle() style.Style {
	if b.animHead == nil {
		return b.rawStyle
	}

	return b.animatedStyle()
}

// DefaultStyle returns the element type's default style.
func (b *elementBase[Self]) DefaultStyle() style.Style {
	if b.defaultStyle == nil {
		return style.Style{}
	}
	return *b.defaultStyle
}

// IntrinsicStyle returns the style that takes precedence over author styles.
func (b *elementBase[Self]) IntrinsicStyle() style.Style {
	if b.intrinsicStyle == nil {
		return style.Style{}
	}
	return *b.intrinsicStyle
}

// IsDirtyStyle reports whether the underlying element needs style resolution.
func (b *elementBase[Self]) IsDirtyStyle() bool {
	if d := internaldom.AsDirtyElement(b.elementStorage); d != nil {
		return d.IsDirtyStyle()
	}
	return false
}

// IsHidden reports whether the element's hidden flag is set.
func (b *elementBase[Self]) IsHidden() bool {
	return b.hidden
}

// Style replaces the author style and returns the element.
func (b *elementBase[Self]) Style(s style.Style) *Self {
	b.assertMutable()
	b.rawStyle = s
	b.markDirtyStyle()

	return b.self
}

func (b *elementBase[Self]) markDirtyStyle() {
	if d := internaldom.AsDirtyElement(b.elementStorage); d != nil {
		d.MarkStyleDirty()
	}
}

// SetStyle replaces the element's author style.
func (b *elementBase[Self]) SetStyle(s style.Style) {
	b.Style(s)
}

// WithClass sets the class attribute and returns the element.
func (b *elementBase[Self]) WithClass(class string) *Self {
	b.SetClass(class)
	return b.self
}

// WithID sets the element's ID and returns the element.
func (b *elementBase[Self]) WithID(id string) *Self {
	b.SetID(id)
	return b.self
}

// WithTabIndex sets the tab index and returns the element.
func (b *elementBase[Self]) WithTabIndex(index int) *Self {
	b.SetTabIndex(index)
	return b.self
}

// Hidden sets the hidden flag and returns the element.
func (b *elementBase[Self]) Hidden(v bool) *Self {
	b.assertMutable()
	b.hidden = v
	if d := internaldom.AsDirtyElement(b.elementStorage); d != nil {
		d.MarkStyleDirty()
	}
	return b.self
}

// SetHidden sets the element's hidden flag.
func (b *elementBase[Self]) SetHidden(v bool) {
	b.Hidden(v)
}

// OnEvent registers a non-nil listener directly on the DOM target.
func (b *elementBase[Self]) OnEvent(typ event.EventType, fn event.Listener) *Self {
	if fn == nil {
		return b.self
	}
	b.AddEventListener(typ, fn)
	return b.self
}

func on[E event.Event, Self any](b *elementBase[Self], typ event.EventType, fn func(E)) *Self {
	if fn == nil {
		return b.self
	}

	return b.OnEvent(typ, func(e event.Event) {
		if typed, ok := e.(E); ok {
			fn(typed)
		}
	})
}

// OnClick registers fn for mouse clicks and returns the element.
// A nil fn is ignored.
func (b *elementBase[Self]) OnClick(fn func(*event.MouseEvent)) *Self {
	return on(b, event.EventClick, fn)
}

// OnPress registers a zero-argument activation listener on click (including
// keyboard Enter/Space activation on buttons) and returns *Self.
func (b *elementBase[Self]) OnPress(fn func()) *Self {
	if fn == nil {
		return b.self
	}

	return on(b, event.EventClick, func(e event.Event) {
		if me, ok := e.(*event.MouseEvent); ok {
			if me.Button == event.ButtonLeft || me.Button == event.ButtonNone {
				fn()
			}
			return
		}
		fn()
	})
}

// OnMouseDown registers a typed mousedown listener and returns *Self.
func (b *elementBase[Self]) OnMouseDown(fn func(*event.MouseEvent)) *Self {
	return on(b, event.EventMouseDown, fn)
}

// OnMouseUp registers a typed mouseup listener and returns *Self.
func (b *elementBase[Self]) OnMouseUp(fn func(*event.MouseEvent)) *Self {
	return on(b, event.EventMouseUp, fn)
}

// OnMouseMove registers a typed mousemove listener and returns *Self.
func (b *elementBase[Self]) OnMouseMove(fn func(*event.MouseEvent)) *Self {
	return on(b, event.EventMouseMove, fn)
}

// OnMouseEnter registers a typed mouseenter listener and returns *Self.
func (b *elementBase[Self]) OnMouseEnter(fn func(*event.MouseEvent)) *Self {
	return on(b, event.EventMouseEnter, fn)
}

// OnMouseLeave registers a typed mouseleave listener and returns *Self.
func (b *elementBase[Self]) OnMouseLeave(fn func(*event.MouseEvent)) *Self {
	return on(b, event.EventMouseLeave, fn)
}

// OnKeyDown registers a typed keydown listener and returns *Self.
func (b *elementBase[Self]) OnKeyDown(fn func(*event.KeyEvent)) *Self {
	return on(b, event.EventKeyDown, fn)
}

// OnKeyUp registers a typed keyup listener and returns *Self.
func (b *elementBase[Self]) OnKeyUp(fn func(*event.KeyEvent)) *Self {
	return on(b, event.EventKeyUp, fn)
}

// OnKey registers a keydown listener filtered by combo via [event.KeyEvent.MatchString]
// and returns *Self.
func (b *elementBase[Self]) OnKey(combo string, fn func(*event.KeyEvent)) *Self {
	if fn == nil {
		return b.self
	}

	return on(b, event.EventKeyDown, func(ke *event.KeyEvent) {
		if !ke.IsComposing && ke.MatchString(combo) {
			fn(ke)
		}
	})
}

// OnFocus registers a typed focus listener and returns *Self.
func (b *elementBase[Self]) OnFocus(fn func(*event.FocusEvent)) *Self {
	return on(b, event.EventFocus, fn)
}

// OnBlur registers a typed blur listener and returns *Self.
func (b *elementBase[Self]) OnBlur(fn func(*event.FocusEvent)) *Self {
	return on(b, event.EventBlur, fn)
}

// OnWheelEvent registers a typed wheel listener and returns *Self.
// Named OnWheelEvent to avoid colliding with [event.Scrollable]'s OnWheel method.
func (b *elementBase[Self]) OnWheelEvent(fn func(*event.WheelEvent)) *Self {
	return on(b, event.EventWheel, fn)
}

// OnSelectionChange registers a typed selectionchange listener and returns *Self.
func (b *elementBase[Self]) OnSelectionChange(fn func(*event.SelectionChangeEvent)) *Self {
	return on(b, event.EventSelectionChange, fn)
}

// SetText replaces the element's children with a single text node containing text,
// updating an existing sole text child in place when possible, and returns *Self.
func (b *elementBase[Self]) SetText(text string) *Self {
	b.assertMutable()
	if first := b.FirstChild(); first != nil && first == b.LastChild() {
		if tn, ok := first.(dom.TextNode); ok {
			tn.SetData(text)
			return b.self
		}
	}

	for c := b.FirstChild(); c != nil; c = b.FirstChild() {
		b.RemoveChild(c)
	}

	doc := b.OwnerDocument()
	if doc == nil {
		doc = orphanDocument
	}
	b.AppendChild(NewTextNode(doc, text))
	return b.self
}

// SetTextf formats text with [fmt.Sprintf] and passes the result to [SetText].
func (b *elementBase[Self]) SetTextf(format string, args ...any) *Self {
	return b.SetText(fmt.Sprintf(format, args...))
}

// Ref stores a pointer to the concrete element into dst (if non-nil) and returns *Self.
func (b *elementBase[Self]) Ref(dst **Self) *Self {
	if dst != nil {
		*dst = b.self
	}
	return b.self
}

// Shared single-property default and intrinsic styles. They are read-only.
var (
	displayInlineStyle      = style.S().Display(style.DisplayInline)
	displayInlineBlockStyle = style.S().Display(style.DisplayInlineBlock)
	displayNoneStyle        = style.S().Display(style.DisplayNone)
)

func newStorage(doc dom.Document, tag string, self dom.Element) elementStorage {
	return internaldom.NewElement(doc, tag, self)
}

func (b *elementBase[Self]) initBase(el elementStorage, self *Self, styles elementStyles) {
	b.elementStorage = el
	b.self = self
	b.defaultStyle = styles.Default
	b.intrinsicStyle = styles.Intrinsic
	if !internaldom.IsCustom(el) {
		internaldom.SetElementCloner(el, b.cloneIn)
	}
}

func (b *elementBase[Self]) cloneIn(doc dom.Document) dom.Element {
	clone := freshElement(doc, any(b.self).(Element))
	if clone != nil {
		clone.SetStyle(b.rawStyle)
		clone.SetHidden(b.hidden)
	}

	return clone
}

func freshElement(doc dom.Document, source Element) Element {
	switch el := source.(type) {
	case *BoxElement:
		return NewBox(doc)
	case *TextElement:
		return NewText(doc)
	case *SpanElement:
		return NewSpan(doc)
	case *BrElement:
		if el.placeholder {
			return NewPlaceholderBr(doc)
		}

		return NewBr(doc)
	case *LabelElement:
		return NewLabel(doc)
	case *ButtonElement:
		return NewButton(doc)
	case *ImageElement:
		return NewImage(doc, el.source)
	case *ProgressElement:
		return NewProgress(doc, el.Value())
	case *CheckboxElement:
		return NewCheckbox(doc, el.Checked())
	case *RadioElement:
		return NewRadio(doc, el.value)
	case *RadioGroupElement:
		return NewRadioGroup(doc)
	case *OptionElement:
		return NewOption(doc, el.value, el.label)
	case *SelectElement:
		return NewSelect(doc)
	case *TextInputElement:
		return NewTextInput(doc, el.editor.CommittedValue())
	case *TextAreaElement:
		return NewTextArea(doc, el.editor.CommittedValue())
	case *OverlayElement:
		return NewOverlay(doc)
	case *DialogElement:
		return NewDialog(doc)
	case *OrderedListElement:
		return NewOrderedList(doc)
	case *UnorderedListElement:
		return NewUnorderedList(doc)
	case *ListItemElement:
		return NewListItem(doc)
	case *TableElement:
		return NewTable(doc)
	case *TableSectionElement:
		switch el.TagName() {
		case "thead":
			return NewTableHeader(doc)
		case "tfoot":
			return NewTableFooter(doc)
		}

		return NewTableBody(doc)
	case *TableRowElement:
		return NewTableRow(doc)
	case *TableCellElement:
		if el.TagName() == "th" {
			return NewTableHeaderCell(doc)
		}

		return NewTableCell(doc)
	}

	return nil
}

var orphanDocument = internaldom.NewOrphanDocument()

func processChildren(parent dom.Element, children []any) {
	for _, child := range children {
		if child == nil {
			continue
		}

		switch v := child.(type) {
		case string:
			parent.AppendChild(NewTextNode(parent.OwnerDocument(), v))
		case dom.Node:
			parent.AppendChild(v)
		case []any:
			processChildren(parent, v)
		case []dom.Node:
			for _, n := range v {
				parent.AppendChild(n)
			}
		case style.Style:
			if styled, ok := parent.(Element); ok {
				styled.SetStyle(styled.RawStyle().Merge(v))
			}
		}
	}
}

// AddChild appends strings and DOM nodes, including those in nested []any
// or []dom.Node slices. Style arguments are merged into the element's style.
func (b *elementBase[Self]) AddChild(children ...any) *Self {
	processChildren(any(b.self).(Element), children)
	return b.self
}

// Role returns the role attribute, or an empty string if unset.
func (b *elementBase[Self]) Role() string {
	role, _ := b.Attribute("role")
	return role
}

// SetRole sets the role attribute.
func (b *elementBase[Self]) SetRole(v string) {
	b.SetAttribute("role", v)
}

// WithRole sets the role attribute and returns the element.
func (b *elementBase[Self]) WithRole(v string) *Self {
	b.SetRole(v)
	return b.self
}

// AccessibleLabel returns the aria-label attribute, or an empty string if unset.
func (b *elementBase[Self]) AccessibleLabel() string {
	label, _ := b.Attribute("aria-label")
	return label
}

// SetAccessibleLabel sets the aria-label attribute.
func (b *elementBase[Self]) SetAccessibleLabel(v string) {
	b.SetAttribute("aria-label", v)
}

// WithAccessibleLabel sets the aria-label attribute and returns the element.
func (b *elementBase[Self]) WithAccessibleLabel(v string) *Self {
	b.SetAccessibleLabel(v)
	return b.self
}

// NewTextNode creates a text node containing s in doc.
func NewTextNode(doc dom.Document, s string) dom.TextNode {
	return doc.CreateTextNode(s)
}
