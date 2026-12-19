package dom

import (
	"github.com/masterkeysrd/kite/core/event"
)

// Implementation defines the set of factory functions and utilities provided
// by the internal/dom package.
type Implementation struct {
	NewDocument     func() Document
	NewElement      func(doc Document, tag string, self Node) Element
	NewTextNode     func(doc Document, data string, self Node) TextNode
	Outer           func(n Node) Node
	IsUANode        func(n Node) bool
	DefaultScroller func(host Element) event.Scrollable
}

var impl Implementation

// RegisterImplementation registers the concrete implementation of the DOM.
// This is called by internal/dom's init() function.
func RegisterImplementation(i Implementation) {
	impl = i
}

// NewDocument creates a document with an empty body.
func NewDocument() Document {
	if impl.NewDocument == nil {
		panic("dom: implementation not registered. Did you forget to import internal/dom?")
	}
	return impl.NewDocument()
}

// NewElement allocates an element with the given tag name and owner document.
func NewElement(doc Document, tag string, self Node) Element {
	return impl.NewElement(doc, tag, self)
}

// NewTextNode allocates a TextNode with the given data and owner document.
func NewTextNode(doc Document, data string, self Node) TextNode {
	return impl.NewTextNode(doc, data, self)
}

// Outer returns the self wrapper for el when one has been adopted.
func Outer(n Node) Node {
	return impl.Outer(n)
}

// IsUANode reports whether n is part of a UA shadow subtree.
func IsUANode(n Node) bool {
	return impl.IsUANode(n)
}

// DefaultScroller returns a new Scrollable implementation for the given host.
func DefaultScroller(host Element) event.Scrollable {
	return impl.DefaultScroller(host)
}

// LayoutOf returns the geometry provider for a node or document, or nil without a host.
func LayoutOf(n Node) Layout {
	if n == nil {
		return nil
	}

	doc, ok := n.(Document)
	if !ok {
		doc = n.OwnerDocument()
	}
	if doc == nil {
		return nil
	}

	host := doc.Host()
	if host == nil {
		return nil
	}

	return host.Layout()
}

// HostAs reports whether the document's host implements T.
func HostAs[T any](doc Document) (T, bool) {
	if doc == nil {
		var zero T
		return zero, false
	}
	h, ok := doc.Host().(T)
	return h, ok
}
