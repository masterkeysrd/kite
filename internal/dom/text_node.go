package dom

import (
	"github.com/masterkeysrd/kite/core/dom"
)

// TextNode is the concrete, exported implementation of TextNode.
type TextNode struct {
	BaseNode
	data string
}

// Compile-time assertion.
var _ dom.TextNode = (*TextNode)(nil)

// NewTextNode allocates a TextNode with the given data and owner document.
// If self is nil, the node's identity is itself.
func NewTextNode(doc dom.Document, data string, self dom.Node) *TextNode {
	if d, ok := doc.(*Document); ok {
		d.assertMutable()
	}

	return newTextNode(data, doc, self)
}

// newTextNode allocates a TextNode with the given data and owner document.
func newTextNode(data string, doc dom.Document, self dom.Node) *TextNode {
	t := &TextNode{data: data}
	t.serial = creationOrder.Add(1)
	t.ownerDocument = doc
	if self == nil {
		t.self = t
	} else {
		t.self = self
	}
	t.kind = dom.KindText
	t.name = "#text"
	return t
}

// Data returns the current text content.
func (t *TextNode) Data() string {
	t.assertInTask()
	return t.data
}

// SetData replaces the text content and notifies the parent's render object.
func (t *TextNode) SetData(data string) {
	t.assertMutable()
	if t.data == data {
		return
	}
	old := t.data
	t.data = data
	if d, ok := t.ownerDocument.(*Document); ok && d != nil {
		d.ranges.clampText(t.self, data)
		d.InvalidateTextNodeCache()
	}
	t.MarkNeedsSync()
	t.recordData(old)
}

// SplitText moves the suffix at a rune offset into a new following sibling.
func (t *TextNode) SplitText(offset int) (dom.TextNode, error) {
	t.assertMutable()
	runes := []rune(t.data)
	if offset < 0 || offset > len(runes) {
		return nil, dom.IndexSizeError
	}

	var right dom.TextNode
	suffix := string(runes[offset:])
	if t.ownerDocument != nil {
		right = t.ownerDocument.CreateTextNode(suffix)
	} else {
		right = NewTextNode(nil, suffix, nil)
	}
	if t.parent != nil {
		t.parent.InsertBefore(right, t.next)
		if d, ok := t.ownerDocument.(*Document); ok {
			d.ranges.splitText(t.self, right, offset)
		}
	}
	t.SetData(string(runes[:offset]))

	return right, nil
}

// ReplaceWith substitutes nodes for this leaf when it has a parent.
func (t *TextNode) ReplaceWith(nodes ...dom.Node) {
	t.replaceWith(nodes)
}

// asBase returns the underlying *BaseNode.
func (t *TextNode) asBase() *BaseNode { return &t.BaseNode }
