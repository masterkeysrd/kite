package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/style"
)

var bodyStyle = style.S().Width(style.Pct(100)).Height(style.Pct(100))

// NewBody creates a detached terminal body with overridable viewport dimensions.
func NewBody() *BoxElement {
	b := &BoxElement{}
	b.initBase(orphanDocument.CreateElement("body", b), b, elementStyles{Default: &bodyStyle})
	return b
}

// BoxElement represents a generic container element (like a HTML <div>).
type BoxElement struct {
	elementBase[BoxElement]
}

var _ Element = (*BoxElement)(nil)

// NewBox creates a new generic box container.
func NewBox(doc dom.Document) *BoxElement {
	b := &BoxElement{}
	b.initBase(doc.CreateElement("box", b), b, elementStyles{})
	return b
}

// Box creates a new generic box container with the given children.
func Box(children ...any) *BoxElement {
	b := NewBox(orphanDocument)
	processChildren(b, children)
	return b
}
