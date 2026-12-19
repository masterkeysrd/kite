package element

import (
	"github.com/masterkeysrd/kite/core/dom"
)

// BoxElement is a general-purpose container for child nodes.
type BoxElement struct {
	elementBase[BoxElement]
}

var _ Element = (*BoxElement)(nil)

// NewBox creates a detached box in doc with the given children.
func NewBox(doc dom.Document, children ...any) *BoxElement {
	el := &BoxElement{}
	el.initBase(doc.CreateElement("box", el), el, elementStyles{})
	return el.AddChild(children...)
}

// Box creates a detached box with the given children.
func Box(children ...any) *BoxElement {
	return NewBox(orphanDocument, children...)
}

// TextElement is a container with inline display by default.
type TextElement struct {
	elementBase[TextElement]
}

var _ Element = (*TextElement)(nil)

// NewText creates a detached text container in doc with the given children.
func NewText(doc dom.Document, children ...any) *TextElement {
	el := &TextElement{}
	el.initBase(doc.CreateElement("text", el), el, elementStyles{Default: &displayInlineStyle})
	return el.AddChild(children...)
}

// Text creates a detached text container with the given children.
func Text(children ...any) *TextElement {
	return NewText(orphanDocument, children...)
}
