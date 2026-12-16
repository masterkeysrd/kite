package element

import (
	"fmt"
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Element is a GFX DOM element with styling, events, and accessibility attributes.
type Element interface {
	dom.Element
	dom.Wrapper
	style.StyledElement

	// SetStyle replaces the element's author style.
	SetStyle(s style.Style)
	// IsHidden reports whether the element's hidden flag is set.
	IsHidden() bool
	// SetHidden sets the element's hidden flag.
	SetHidden(v bool)

	// Listeners returns the listeners recorded by the element's event helpers.
	Listeners() []PendingListener
	// DispatchEvent dispatches e with the element as its target.
	DispatchEvent(e event.Event)

	// Role returns the role attribute, or an empty string if unset.
	Role() string
	// SetRole sets the role attribute.
	SetRole(string)
	// AccessibleLabel returns the aria-label attribute, or an empty string if unset.
	AccessibleLabel() string
	// SetAccessibleLabel sets the aria-label attribute.
	SetAccessibleLabel(string)
}

type elementBase[Self any] struct {
	self *Self
	dom.Element

	rawStyle style.Style

	// defaultStyle and intrinsicStyle point at styles shared by every element
	// of the type, or at a copy owned by this element. The pointees are never
	// mutated; nil means an empty style.
	defaultStyle   *style.Style
	intrinsicStyle *style.Style

	hidden    bool
	listeners []PendingListener
}

// PendingListener pairs an event type with its registered callback.
type PendingListener struct {
	// Typ identifies the event type that triggers Fn.
	Typ event.EventType
	// Fn is the callback registered for Typ.
	Fn event.Listener
}

// Unwrap returns the underlying DOM element.
func (b *elementBase[Self]) Unwrap() dom.Node {
	return b.Element
}

func (b *elementBase[Self]) assertMutable() {
	if internaldom.CheckPhases {
		internaldom.AssertMutable(b.Element)
	}
}

// RawStyle returns the element's author style before the cascade is applied.
func (b *elementBase[Self]) RawStyle() style.Style {
	return b.rawStyle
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
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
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
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
		d.MarkStyleDirty()
	}
	return b.self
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
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
		d.MarkStyleDirty()
	}
	return b.self
}

// SetHidden sets the element's hidden flag.
func (b *elementBase[Self]) SetHidden(v bool) {
	b.Hidden(v)
}

// Listeners returns the listeners recorded by OnEvent, in registration order.
func (b *elementBase[Self]) Listeners() []PendingListener {
	return b.listeners
}

// DispatchEvent dispatches e along the element's event path, following
// host and overlay anchor links when a node has no parent.
func (b *elementBase[Self]) DispatchEvent(e event.Event) {
	var path []event.EventTarget
	for cur := any(b.self).(dom.Node); cur != nil; {
		path = append(path, cur)
		parent := cur.Parent()
		if parent == nil {
			if et := cur.EventTarget(); et != nil {
				if host, ok := et.(dom.Node); ok && host != cur {
					cur = host
					continue
				}
			}
			if ov, ok := cur.(interface{ Anchor() dom.Node }); ok {
				if anchor := ov.Anchor(); anchor != nil {
					cur = anchor
					continue
				}
			}
			if doc := cur.OwnerDocument(); doc != nil && cur != doc {
				cur = doc
				continue
			}
			break
		}
		cur = parent
	}
	slices.Reverse(path)

	dispatcher := event.NewDispatcher()
	dispatcher.Dispatch(e, path)
}

// OnEvent registers fn for typ and returns the element. A nil fn is ignored.
func (b *elementBase[Self]) OnEvent(typ event.EventType, fn event.Listener) *Self {
	if fn == nil {
		return b.self
	}
	b.listeners = append(b.listeners, PendingListener{Typ: typ, Fn: fn})
	b.AddEventListener(typ, fn)
	return b.self
}

// OnClick registers fn for mouse clicks and returns the element.
// A nil fn is ignored.
func (b *elementBase[Self]) OnClick(fn func(*event.MouseEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventClick, func(e event.Event) {
		if me, ok := e.(*event.MouseEvent); ok {
			fn(me)
		}
	})
}

// OnPress registers a zero-argument activation listener on click (including
// keyboard Enter/Space activation on buttons) and returns *Self.
func (b *elementBase[Self]) OnPress(fn func()) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventClick, func(e event.Event) {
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
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventMouseDown, func(e event.Event) {
		if me, ok := e.(*event.MouseEvent); ok {
			fn(me)
		}
	})
}

// OnMouseUp registers a typed mouseup listener and returns *Self.
func (b *elementBase[Self]) OnMouseUp(fn func(*event.MouseEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventMouseUp, func(e event.Event) {
		if me, ok := e.(*event.MouseEvent); ok {
			fn(me)
		}
	})
}

// OnMouseMove registers a typed mousemove listener and returns *Self.
func (b *elementBase[Self]) OnMouseMove(fn func(*event.MouseEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventMouseMove, func(e event.Event) {
		if me, ok := e.(*event.MouseEvent); ok {
			fn(me)
		}
	})
}

// OnMouseEnter registers a typed mouseenter listener and returns *Self.
func (b *elementBase[Self]) OnMouseEnter(fn func(*event.MouseEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventMouseEnter, func(e event.Event) {
		if me, ok := e.(*event.MouseEvent); ok {
			fn(me)
		}
	})
}

// OnMouseLeave registers a typed mouseleave listener and returns *Self.
func (b *elementBase[Self]) OnMouseLeave(fn func(*event.MouseEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventMouseLeave, func(e event.Event) {
		if me, ok := e.(*event.MouseEvent); ok {
			fn(me)
		}
	})
}

// OnKeyDown registers a typed keydown listener and returns *Self.
func (b *elementBase[Self]) OnKeyDown(fn func(*event.KeyEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventKeyDown, func(e event.Event) {
		if ke, ok := e.(*event.KeyEvent); ok {
			fn(ke)
		}
	})
}

// OnKeyUp registers a typed keyup listener and returns *Self.
func (b *elementBase[Self]) OnKeyUp(fn func(*event.KeyEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventKeyUp, func(e event.Event) {
		if ke, ok := e.(*event.KeyEvent); ok {
			fn(ke)
		}
	})
}

// OnKeyPress registers a typed keypress listener and returns *Self.
func (b *elementBase[Self]) OnKeyPress(fn func(*event.KeyEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventKeyPress, func(e event.Event) {
		if ke, ok := e.(*event.KeyEvent); ok {
			fn(ke)
		}
	})
}

// OnKey registers a keydown listener filtered by combo via [event.KeyEvent.MatchString]
// and returns *Self.
func (b *elementBase[Self]) OnKey(combo string, fn func(*event.KeyEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventKeyDown, func(e event.Event) {
		if ke, ok := e.(*event.KeyEvent); ok && ke.MatchString(combo) {
			fn(ke)
		}
	})
}

// OnFocus registers a typed focus listener and returns *Self.
func (b *elementBase[Self]) OnFocus(fn func(*event.FocusEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventFocus, func(e event.Event) {
		if fe, ok := e.(*event.FocusEvent); ok {
			fn(fe)
		}
	})
}

// OnBlur registers a typed blur listener and returns *Self.
func (b *elementBase[Self]) OnBlur(fn func(*event.FocusEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventBlur, func(e event.Event) {
		if fe, ok := e.(*event.FocusEvent); ok {
			fn(fe)
		}
	})
}

// OnWheelEvent registers a typed wheel listener and returns *Self.
// Named OnWheelEvent to avoid colliding with [event.Scrollable]'s OnWheel method.
func (b *elementBase[Self]) OnWheelEvent(fn func(*event.WheelEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventWheel, func(e event.Event) {
		if we, ok := e.(*event.WheelEvent); ok {
			fn(we)
		}
	})
}

// OnSelectionChange registers a typed selectionchange listener and returns *Self.
func (b *elementBase[Self]) OnSelectionChange(fn func(*event.SelectionChangeEvent)) *Self {
	if fn == nil {
		return b.self
	}
	return b.OnEvent(event.EventSelectionChange, func(e event.Event) {
		if se, ok := e.(*event.SelectionChangeEvent); ok {
			fn(se)
		}
	})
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

// initBase wires the element base. defaultStyle and the optional
// intrinsicStyle must point at read-only shared values or at a copy owned by
// the element; nil means an empty style.
func (b *elementBase[Self]) initBase(
	el dom.Element,
	self *Self,
	defaultStyle *style.Style,
	intrinsicStyle ...*style.Style,
) {
	b.Element = el
	b.self = self
	b.defaultStyle = defaultStyle
	if len(intrinsicStyle) > 0 {
		b.intrinsicStyle = intrinsicStyle[0]
	}
}

var orphanDocument = dom.NewDocument()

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
	return doc.CreateTextNode(s, nil)
}
