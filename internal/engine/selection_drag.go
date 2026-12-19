package engine

import (
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// SelectionDrag keeps the fixed endpoint of a host's pointer selection.
type SelectionDrag struct {
	anchor dom.Node
	offset int
}

// Handle applies a mouse default action on the host loop after dispatch.
func (d *SelectionDrag) Handle(
	doc dom.Document,
	layout InputLayout,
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
		target, _ := ev.OriginalTarget().(dom.Node)
		if hasDisabledAncestor(target) {
			doc.Selection().RemoveAllRanges()

			return
		}

		node, offset := layout.NodeAtPoint(ev.Screen.X, ev.Screen.Y)
		doc.Selection().RemoveAllRanges()
		if node == nil || node.OwnerDocument() != doc || !node.IsConnected() {
			return
		}

		d.anchor, d.offset = node, clampRangeOffset(node, offset)
		r := doc.CreateRange()
		r.SetStart(node, d.offset)
		r.Collapse(true)
		doc.Selection().AddRange(r)
	case event.EventMouseMove:
		if d.anchor == nil {
			return
		}
		detached := d.anchor.OwnerDocument() != doc || !d.anchor.IsConnected()
		if ev.Button != event.ButtonLeft || detached {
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

func (d *SelectionDrag) extend(
	doc dom.Document,
	layout InputLayout,
	ev *event.MouseEvent,
) {
	node, offset := layout.NodeAtPoint(ev.Screen.X, ev.Screen.Y)
	if node == nil || node.OwnerDocument() != doc || !node.IsConnected() {
		return
	}
	owner, ok := doc.(*internaldom.Document)
	if !ok || doc.Selection().RangeCount() == 0 {
		return
	}

	d.offset = clampRangeOffset(d.anchor, d.offset)
	offset = clampRangeOffset(node, offset)
	r := doc.Selection().GetRangeAt(0)
	if owner.ComparePositions(d.anchor, d.offset, node, offset) <= 0 {
		r.SetStart(d.anchor, d.offset)
		r.SetEnd(node, offset)
	} else {
		r.SetStart(node, offset)
		r.SetEnd(d.anchor, d.offset)
	}
}

func (d *SelectionDrag) finish(selection dom.Selection) {
	d.anchor = nil
	if selection.RangeCount() > 0 && selection.GetRangeAt(0).IsCollapsed() {
		selection.RemoveAllRanges()
	}
}

func clampRangeOffset(n dom.Node, offset int) int {
	if offset < 0 {
		return 0
	}
	if text, ok := n.(dom.TextNode); ok {
		return min(offset, utf8.RuneCountInString(text.Data()))
	}
	count := 0
	for range internaldom.LayoutChildren(n) {
		count++
	}

	return min(offset, count)
}
