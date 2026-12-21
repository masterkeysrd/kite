package engine

import (
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

// SelectionDrag tracks the node where a host's pointer selection began.
type SelectionDrag struct {
	anchor dom.Node
}

// Handle applies a mouse default action on the host loop after dispatch.
func (d *SelectionDrag) Handle(
	doc dom.Document,
	il InputLayout,
	hit dom.Node,
	ev *event.MouseEvent,
) {
	switch ev.Type() {
	case event.EventMouseDown:
		if ev.Button != event.ButtonLeft {
			return
		}
		d.anchor = nil
		_, localSelection := ev.Target().(event.SelectionProvider)
		if ev.DefaultPrevented() || localSelection {
			return
		}
		if draggableSource(hit) != nil || internaldom.IsInert(hit) {
			return
		}
		if hasDisabledAncestor(hit) || insideActivationControl(hit) {
			doc.Selection().RemoveAllRanges()

			return
		}

		if d.startUserSelect(doc, il, hit) {
			return
		}

		node, offset := il.NodeAtPoint(ev.Screen.X, ev.Screen.Y)
		if node == nil || node.OwnerDocument() != doc || !node.IsConnected() {
			doc.Selection().RemoveAllRanges()

			return
		}
		if err := doc.Selection().Collapse(node, clampRangeOffset(node, offset)); err == nil {
			d.anchor = node
		}
	case event.EventMouseMove:
		if d.anchor == nil {
			return
		}
		if d.anchor.OwnerDocument() != doc || !d.anchor.IsConnected() {
			d.anchor = nil

			return
		}
		if !ev.Buttons.Has(event.ButtonsPrimary) {
			d.finish(doc.Selection())

			return
		}
		if !ev.DefaultPrevented() {
			d.extend(doc, il, ev)
		}
	case event.EventMouseUp:
		if d.anchor != nil {
			d.finish(doc.Selection())
		}
	}
}

// startUserSelect applies user-select to a mouse down on hit. It reports
// whether the press was fully handled: unselectable content clears the
// selection and user-select: all selects the whole element, so neither starts
// a drag.
func (d *SelectionDrag) startUserSelect(doc dom.Document, il InputLayout, hit dom.Node) bool {
	switch il.EffectiveUserSelect(hit) {
	case layout.UserSelectNone:
		doc.Selection().RemoveAllRanges()

		return true
	case layout.UserSelectAll:
		root := il.UserSelectAllRoot(hit)
		if root == nil {
			return false
		}
		if err := doc.Selection().SelectAllChildren(root); err != nil {
			doc.Selection().RemoveAllRanges()
		}

		return true
	default:
		return false
	}
}

func insideActivationControl(hit dom.Node) bool {
	for cur := hit; cur != nil; cur = cur.Parent() {
		if el, ok := cur.(dom.Element); ok {
			switch el.TagName() {
			case "button", "checkbox", "radio":
				return true
			}
		}
	}

	return false
}

func (d *SelectionDrag) extend(doc dom.Document, il InputLayout, ev *event.MouseEvent) {
	node, offset := il.NodeAtPoint(ev.Screen.X, ev.Screen.Y)
	if node == nil || node.OwnerDocument() != doc || !node.IsConnected() {
		return
	}
	if il.EffectiveUserSelect(node) == layout.UserSelectNone || internaldom.IsInert(node) {
		return
	}
	sel := doc.Selection()
	if sel.AnchorNode() != d.anchor {
		d.anchor = nil

		return
	}
	if err := sel.Extend(node, clampRangeOffset(node, offset)); err != nil {
		d.anchor = nil
	}
}

func (d *SelectionDrag) finish(selection dom.Selection) {
	d.anchor = nil
	if selection.IsCollapsed() {
		selection.RemoveAllRanges()
	}
}

func clampRangeOffset(n dom.Node, offset int) int {
	if offset < 0 {
		return 0
	}
	if n.Kind() == dom.KindText {
		return min(offset, utf8.RuneCountInString(n.(dom.TextNode).Data()))
	}
	count := 0
	for range n.ChildNodes() {
		count++
	}

	return min(offset, count)
}
