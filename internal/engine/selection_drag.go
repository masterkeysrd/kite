package engine

import (
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

// SelectionDrag tracks the node where a host's pointer selection began.
type SelectionDrag struct {
	anchor dom.Node
}

// Handle applies a mouse default action on the host loop after dispatch.
func (d *SelectionDrag) Handle(
	doc dom.Document,
	layout InputLayout,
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
		if hasDisabledAncestor(hit) || insideActivationControl(hit) {
			doc.Selection().RemoveAllRanges()

			return
		}

		node, offset := layout.NodeAtPoint(ev.Screen.X, ev.Screen.Y)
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
		if ev.Button != event.ButtonLeft {
			d.finish(doc.Selection())

			return
		}
		if !ev.DefaultPrevented() {
			d.extend(doc, layout, ev)
		}
	case event.EventMouseUp:
		if d.anchor != nil {
			d.finish(doc.Selection())
		}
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

func (d *SelectionDrag) extend(doc dom.Document, layout InputLayout, ev *event.MouseEvent) {
	node, offset := layout.NodeAtPoint(ev.Screen.X, ev.Screen.Y)
	if node == nil || node.OwnerDocument() != doc || !node.IsConnected() {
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
