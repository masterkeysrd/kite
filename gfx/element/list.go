package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
)

// UnorderedListElement is a list whose items are marked with discs, like an HTML ul.
type UnorderedListElement struct {
	elementBase[UnorderedListElement]
}

// OrderedListElement is a list whose items are numbered, like an HTML ol.
type OrderedListElement struct {
	elementBase[OrderedListElement]
}

// ListItemElement is one entry of a list, like an HTML li. Its marker is drawn
// by the layout from the list's ListStyleType.
type ListItemElement struct {
	elementBase[ListItemElement]
}

var (
	_ Element = (*UnorderedListElement)(nil)
	_ Element = (*OrderedListElement)(nil)
	_ Element = (*ListItemElement)(nil)
)

// listIndent leaves room for a marker such as a disc or a two-digit number.
const listIndent = 28

// Shared, read-only default styles of the list family.
var (
	defaultUnorderedListStyle = style.S().
					Display(style.DisplayBlock).
					ListStyleType(style.ListStyleDisc).
					PaddingLeft(listIndent)
	defaultOrderedListStyle = style.S().
				Display(style.DisplayBlock).
				ListStyleType(style.ListStyleDecimal).
				PaddingLeft(listIndent)
	defaultListItemStyle = style.S().Display(style.DisplayListItem)
)

// NewUnorderedList creates a detached bulleted list in doc with the given children.
func NewUnorderedList(doc dom.Document, children ...any) *UnorderedListElement {
	el := &UnorderedListElement{}
	el.initBase(
		doc.CreateElement("ul", el),
		el,
		elementStyles{Default: &defaultUnorderedListStyle},
	)
	return el.AddChild(children...)
}

// UL creates a detached bulleted list with the given children.
func UL(children ...any) *UnorderedListElement {
	return NewUnorderedList(orphanDocument, children...)
}

// NewOrderedList creates a detached numbered list in doc with the given children.
func NewOrderedList(doc dom.Document, children ...any) *OrderedListElement {
	el := &OrderedListElement{}
	el.initBase(
		doc.CreateElement("ol", el),
		el,
		elementStyles{Default: &defaultOrderedListStyle},
	)
	return el.AddChild(children...)
}

// OL creates a detached numbered list with the given children.
func OL(children ...any) *OrderedListElement {
	return NewOrderedList(orphanDocument, children...)
}

// NewListItem creates a detached list item in doc with the given children.
func NewListItem(doc dom.Document, children ...any) *ListItemElement {
	el := &ListItemElement{}
	el.initBase(doc.CreateElement("li", el), el, elementStyles{Default: &defaultListItemStyle})
	return el.AddChild(children...)
}

// LI creates a detached list item with the given children.
func LI(children ...any) *ListItemElement {
	return NewListItem(orphanDocument, children...)
}
