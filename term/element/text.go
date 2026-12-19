package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// textStorage keeps the embedded field private so programs cannot read or replace it.
type textStorage = internaldom.TextStorage

// TextElement represents a text node in the logical tree.
type TextElement struct{ textStorage }

var _ dom.TextNode = (*TextElement)(nil)

// NewText creates a new text node.
func NewText(doc dom.Document, data string) *TextElement {
	t := &TextElement{}
	t.textStorage = internaldom.NewTextNode(doc, data, t)

	return t
}

// Text creates a new text node with the given data.
func Text(data string) *TextElement {
	return NewText(orphanDocument, data)
}
