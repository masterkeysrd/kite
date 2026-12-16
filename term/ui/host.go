package ui

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
)

// CreateRoot renders into container without replacing it. The engine owns a
// root on its body until Stop. Callers unmount roots on their own elements.
// Without a document loop, callers also unmount body roots. A nil container
// yields an inert root.
func CreateRoot(container dom.Element) *kitex.Root {
	return vdom.CreateRoot(container, vdom.Config{Text: textFactory{}})
}

// textFactory preserves the concrete node exposed to terminal DOM traversals.
type textFactory struct{}

var _ vdom.TextFactory = textFactory{}

// NewText creates a terminal text wrapper on the document loop.
func (textFactory) NewText(doc dom.Document, data string) dom.TextNode {
	return element.NewText(doc, data)
}

// ClearAllSubscriptions releases Kitex listeners on n and its descendants.
func ClearAllSubscriptions(n dom.Node) { vdom.ClearAllSubscriptions(n) }
