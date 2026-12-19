package element

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/style"
)

// Element is the interface satisfied by every native element type. It extends
// [dom.Element] so wrapper elements can participate directly in logical-tree
// APIs while still exposing builder-oriented style and state helpers.
type Element interface {
	dom.Element

	style.StyledElement

	// SetStyle replaces the author-set style for this element and marks style dirty.
	SetStyle(s style.Style)

	// IsHidden reports whether the element is in the hidden state.
	IsHidden() bool

	// SetHidden sets or clears the element's hidden state and marks style dirty.
	SetHidden(v bool)

	// DispatchEvent fires an event that propagates through the DOM tree.
	DispatchEvent(e event.Event)

	// SetCursorNavigable sets whether the element is cursor-navigable.
	SetCursorNavigable(bool)
	// IsCursorNavigable reports whether the element is cursor-navigable.
	IsCursorNavigable() bool
}

// elementBase is the shared data and method set embedded by every concrete
// native element type. The type parameter Self is the concrete element type,
// which allows modifier methods to return *Self for type-precise chaining.
//
// Pattern: every concrete type T embeds elementBase[T] and sets self=self
// inside its constructor (see box.go for a worked example).
//
// The self-pointer is the only slightly clever part of this design; it is
// documented here so that contributors can extend elements without confusion.
type elementBase[Self any] struct {
	// self is the back-pointer to the concrete *Self value. Set once in
	// the constructor; must not be changed after construction.
	self *Self

	// el is the underlying DOM element. It is created once at construction
	// time by calling Document.CreateElement or, when no document is
	// available, by using the orphan document.
	dom.Element

	// rawStyle holds the author-set sparse style. Replaced wholesale by
	// Style();
	rawStyle style.Style

	// defaultStyle points at the element-type default style shared by every
	// element of the type. The pointee is never mutated; nil means empty.
	defaultStyle *style.Style

	// intrinsicStyle points at the UA-mandated forced style shared by every
	// element of the type. Properties set here cannot be overridden by the
	// author. The pointee is never mutated; nil means empty.
	intrinsicStyle *style.Style

	// hidden is an intrinsic boolean state flag.
	hidden bool

	onConnect    []func()
	onDisconnect []func()

	cursorNavigable bool
	caret           *CaretController
}

type elementStyles struct {
	Default   *style.Style
	Intrinsic *style.Style
}

// --- Element interface implementation ----------------------------------------

// Unwrap returns the underlying [dom.Node].
func (b *elementBase[Self]) Unwrap() dom.Node { return b.Element }

func (b *elementBase[Self]) assertMutable() {
	if internaldom.CheckPhases {
		internaldom.AssertMutable(b.Element)
	}
}

// RawStyle returns the author-set style for this element.
func (b *elementBase[Self]) RawStyle() style.Style { return b.rawStyle }

// DefaultStyle returns the element-type default style.
func (b *elementBase[Self]) DefaultStyle() style.Style {
	if b.defaultStyle == nil {
		return style.Style{}
	}
	return *b.defaultStyle
}

// IntrinsicStyle returns the UA-mandated forced style for this element.
// Properties set here have the highest cascade precedence; authors cannot
// override them via Style(). Most elements return an empty style.S(). Replaced
// and compound elements return a sparse Style with UA-forced properties
// (e.g. Display:InlineBlock, OverflowX:Clip). See ADR-010.
func (b *elementBase[Self]) IntrinsicStyle() style.Style {
	if b.intrinsicStyle == nil {
		return style.Style{}
	}
	return *b.intrinsicStyle
}

// IsDirtyStyle reports whether this element's style needs re-resolution.
func (b *elementBase[Self]) IsDirtyStyle() bool {
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
		return d.IsDirtyStyle()
	}
	return false
}

// IsHidden reports whether the element is hidden.
func (b *elementBase[Self]) IsHidden() bool { return b.hidden }

// --- Fluent modifier methods (return *Self for type-precise chaining) --------

// Style replaces the element's style wholesale and returns *Self.
// Calling Style twice discards the first call; style composition belongs at
// the [style.Style] value level via Style.Merge.
func (b *elementBase[Self]) Style(s style.Style) *Self {
	b.assertMutable()
	b.rawStyle = s
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
		d.MarkStyleDirty()
	}
	return b.self
}

// SetStyle replaces the element's style wholesale and marks style dirty.
func (b *elementBase[Self]) SetStyle(s style.Style) {
	b.Style(s)
}

// WithClass sets the string classification tag and returns *Self.
func (b *elementBase[Self]) WithClass(class string) *Self {
	b.SetClass(class)
	return b.self
}

// WithID sets the element's identifier and returns *Self.
func (b *elementBase[Self]) WithID(id string) *Self {
	b.SetID(id)
	return b.self
}

// WithTabIndex sets the tab index on the element and returns *Self.
func (b *elementBase[Self]) WithTabIndex(index int) *Self {
	b.SetTabIndex(index)
	return b.self
}

// Hidden sets or clears the hidden state and returns *Self.
func (b *elementBase[Self]) Hidden(v bool) *Self {
	b.assertMutable()
	b.hidden = v
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
		d.MarkStyleDirty()
	}
	return b.self
}

// SetHidden sets or clears the hidden state and marks style dirty.
func (b *elementBase[Self]) SetHidden(v bool) {
	b.Hidden(v)
}

// ScrollbarX enables or disables the horizontal scrollbar and returns *Self.
func (b *elementBase[Self]) ScrollbarX(v bool) *Self {
	b.assertMutable()
	b.rawStyle = b.rawStyle.ScrollbarX(v)
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
		d.MarkStyleDirty()
	}
	return b.self
}

// ScrollbarY enables or disables the vertical scrollbar and returns *Self.
func (b *elementBase[Self]) ScrollbarY(v bool) *Self {
	b.assertMutable()
	b.rawStyle = b.rawStyle.ScrollbarY(v)
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
		d.MarkStyleDirty()
	}
	return b.self
}

// DispatchEvent fires an event that propagates through the DOM tree.
func (b *elementBase[Self]) DispatchEvent(e event.Event) {
	internaldom.DispatchEvent(any(b.self).(dom.Node), e)
}

// OnEvent registers a non-nil listener directly on the DOM target.
func (b *elementBase[Self]) OnEvent(typ event.EventType, fn event.Listener) *Self {
	if fn == nil {
		return b.self
	}
	b.AddEventListener(typ, fn)
	return b.self
}

var _ dom.Lifecycle = (*elementBase[BoxElement])(nil)

// OnConnect registers fn to run each time the element enters the live document.
func (b *elementBase[Self]) OnConnect(fn func()) *Self {
	if fn != nil {
		b.onConnect = append(b.onConnect, fn)
	}
	return b.self
}

// OnDisconnect registers fn to run just before the element leaves the live document.
func (b *elementBase[Self]) OnDisconnect(fn func()) *Self {
	if fn != nil {
		b.onDisconnect = append(b.onDisconnect, fn)
	}
	return b.self
}

func (b *elementBase[Self]) OnConnected() {
	for _, fn := range b.onConnect {
		fn()
	}
}

func (b *elementBase[Self]) OnDisconnected() {
	for _, fn := range b.onDisconnect {
		fn()
	}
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

// OnClick registers a typed click listener and returns *Self.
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
		if ke.MatchString(combo) {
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

// AddChild adds child as the last child of this element and returns the element itself
// for fluent chaining.
func (b *elementBase[Self]) AddChild(child dom.Node) *Self {
	b.AppendChild(child)
	return b.self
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
	b.AppendChild(NewText(doc, text))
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

// --- Internal helpers --------------------------------------------------------

func (b *elementBase[Self]) initBase(el dom.Element, self *Self, styles elementStyles) {
	b.Element = el
	b.self = self
	b.defaultStyle = styles.Default
	b.intrinsicStyle = styles.Intrinsic
}

// Shared single-property default and intrinsic styles. They are read-only.
var (
	displayBlockStyle       = style.S().Display(style.DisplayBlock)
	displayInlineStyle      = style.S().Display(style.DisplayInline)
	displayInlineBlockStyle = style.S().Display(style.DisplayInlineBlock)
)

var orphanDocument = internaldom.NewOrphanDocument()

func processChildren(parent dom.Element, children []any) {
	for _, child := range children {
		if child == nil {
			continue
		}

		switch v := child.(type) {
		case string:
			parent.AppendChild(NewText(orphanDocument, v))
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
