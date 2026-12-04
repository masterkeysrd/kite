package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/desktop/style"
)

// ViewElement is a general-purpose container for child nodes.
type ViewElement struct {
	elementBase[ViewElement]
}

var _ Element = (*ViewElement)(nil)

// NewView creates a detached view in doc with the given children.
func NewView(doc dom.Document, children ...any) *ViewElement {
	el := &ViewElement{}
	el.initBase(doc.CreateElement("view", el), el, style.S())
	return el.AddChild(children...)
}

// View creates a detached view with the given children.
func View(children ...any) *ViewElement {
	return NewView(orphanDocument, children...)
}

// TextElement is a container with inline display by default.
type TextElement struct {
	elementBase[TextElement]
}

var _ Element = (*TextElement)(nil)

// NewText creates a detached text container in doc with the given children.
func NewText(doc dom.Document, children ...any) *TextElement {
	el := &TextElement{}
	el.initBase(
		doc.CreateElement("text", el), el,
		style.S().Display(style.DisplayInline),
	)
	return el.AddChild(children...)
}

// Text creates a detached text container with the given children.
func Text(children ...any) *TextElement {
	return NewText(orphanDocument, children...)
}

// ScrollViewElement scrolls overflowing content vertically and hides horizontal
// overflow by default.
type ScrollViewElement struct {
	elementBase[ScrollViewElement]
}

var _ Element = (*ScrollViewElement)(nil)

// NewScrollView creates a detached scroll container in doc with the given children.
func NewScrollView(doc dom.Document, children ...any) *ScrollViewElement {
	el := &ScrollViewElement{}
	el.initBase(
		doc.CreateElement("scroll-view", el), el,
		style.S().
			OverflowY(style.OverflowAuto).
			OverflowX(style.OverflowHidden),
	)
	return el.AddChild(children...)
}

// ScrollView creates a detached scroll container with the given children.
func ScrollView(children ...any) *ScrollViewElement {
	return NewScrollView(orphanDocument, children...)
}
