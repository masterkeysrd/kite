package dom

import (
	"maps"

	"github.com/masterkeysrd/kite/core/dom"
)

// SetElementCloner registers a built-in element's private clone constructor.
func SetElementCloner(storage ElementStorage, fn func(dom.Document) dom.Element) {
	el := AsDirtyElement(storage).(*Element)
	el.assertMutable()
	el.cloner = fn
}

// CloneNode copies the public tree without sharing runtime state or listeners.
func (b *BaseNode) CloneNode(deep bool) dom.Node {
	b.assertMutable()
	if b.inUASubtree {
		return nil
	}

	return b.cloneInto(b.ownerDocument, deep)
}

// ImportNode copies a public non-document node without detaching the source.
func (d *Document) ImportNode(node dom.Node, deep bool) dom.Node {
	d.assertMutable()
	b := asBase(node)
	if b == nil {
		return nil
	}
	b.assertInTask()
	if b.kind == dom.KindDocument || b.inUASubtree {
		return nil
	}

	return b.cloneInto(d, deep)
}

func (b *BaseNode) cloneInto(doc dom.Document, deep bool) dom.Node {
	var clone dom.Node
	switch b.kind {
	case dom.KindDocument:
		doc = newEmptyDocument()
		clone = doc
	case dom.KindDocumentFragment:
		clone = doc.CreateDocumentFragment()
	case dom.KindText:
		return doc.CreateTextNode(b.self.(dom.TextNode).Data())
	case dom.KindElement:
		clone = cloneElement(b.self.(dom.Element), doc)
	}
	if !deep {
		return clone
	}

	for child := range b.ChildNodes() {
		if IsUANode(child) {
			continue
		}
		copyNode := treeNode(child).cloneInto(doc, true)
		if b.kind == dom.KindDocument && child == b.ownerDocument.Body() {
			doc.(*Document).body = copyNode.(dom.Element)
		}
		clone.AppendChild(copyNode)
	}

	return clone
}

func cloneElement(src dom.Element, doc dom.Document) dom.Element {
	from := AsDirtyElement(src).(*Element)
	var dst dom.Element
	if from.cloner != nil {
		dst = from.cloner(doc)
	}
	if dst == nil {
		dst = doc.CreateElement(src.TagName())
	}

	to := AsDirtyElement(dst).(*Element)
	to.id, to.class = from.id, from.class
	to.attributes = maps.Clone(from.attributes)
	to.attributeNames = from.GetAttributeNames()
	to.tabIndex, to.hasTabIndex = from.tabIndex, from.hasTabIndex

	return dst
}
