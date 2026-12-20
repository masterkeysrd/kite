package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Custom gives an embedding type the [Element] methods, ordinary children,
// and builders such as Style, OnClick and WithID that return *Self. Define
// DefaultStyle on Self for defaults and implement dom.Lifecycle on *Self
// for connection callbacks. IntrinsicStyle is empty; closed subtrees are
// reserved for built-in controls.
//
// Use [Custom.Init] like [Box] for later adoption or [Custom.InitIn] like
// [NewBox] to bind a document before attaching the element.
//
//	type Card struct{ element.Custom[Card] }
//
//	c := &Card{}
//	c.Init(c, "x-card")
//	c.AddEventListener(event.EventClick, func(e event.Event) {
//		_ = e.Target() == c // true
//	})
//	doc.Body().AppendChild(c)
type Custom[Self any] struct{ elementBase[Self] }

type customOwner[Self any] interface {
	Element
	customBase() *Custom[Self]
}

func (c *Custom[Self]) customBase() *Custom[Self] { return c }

// Init creates a detached element for later adoption, like [Box]. Use
// [Custom.InitIn] when the element needs its document before attachment.
// Calling either initializer more than once on the same value panics.
func (c *Custom[Self]) Init(self *Self, tag string) {
	c.InitIn(orphanDocument, self, tag)
}

// InitIn creates a detached element owned by doc, like [NewBox]. Use it
// on the document's loop when ownership is needed before attachment, or
// [Custom.Init] for later adoption. A nil document, a mismatched embedding
// element or a second call to either initializer panics.
func (c *Custom[Self]) InitIn(doc dom.Document, self *Self, tag string) {
	if c.self != nil {
		panic("element.Custom: Init called twice")
	}
	if doc == nil {
		panic("element.Custom.InitIn: nil document")
	}

	owner, ok := any(self).(customOwner[Self])
	if !ok || self == nil || owner.customBase() != c {
		panic("element.Custom: Init requires the embedding element")
	}

	storage := internaldom.NewCustomElement(doc, tag, owner)
	c.initBase(storage, self, elementStyles{})
}
