package dom

import (
	"unicode/utf8"
	"weak"

	"github.com/masterkeysrd/kite/core/dom"
)

type rangeRegistry []weak.Pointer[liveRange]

func (d *Document) newRange(start, end boundary) *liveRange {
	d.assertMutable()
	if len(d.ranges) == cap(d.ranges) {
		d.ranges.adjust(nil)
	}
	r := &liveRange{doc: d, start: start, end: end}
	d.ranges = append(d.ranges, weak.Make(r))

	return r
}

func (refs *rangeRegistry) adjust(move func(boundary) boundary) {
	live := (*refs)[:0]
	for _, ref := range *refs {
		r := ref.Value()
		if r == nil {
			continue
		}
		live = append(live, ref)
		if move != nil {
			r.update(move(r.start), move(r.end))
		}
	}
	clear((*refs)[len(live):])
	*refs = live
}

func (refs *rangeRegistry) insertBefore(parent, ref dom.Node) {
	if len(*refs) == 0 {
		return
	}
	index := indexInParent(ref)
	refs.adjust(func(p boundary) boundary {
		if p.node == parent && p.offset > index {
			p.offset++
		}

		return p
	})
}

func (refs *rangeRegistry) removeChild(parent, child dom.Node) {
	if len(*refs) == 0 {
		return
	}
	index := indexInParent(child)
	refs.adjust(func(p boundary) boundary {
		switch {
		case p.node == parent && p.offset > index:
			p.offset--
		case child.Contains(p.node), IsUANode(p.node) && child.Contains(Outer(p.node)):
			return boundary{node: parent, offset: index}
		}

		return p
	})
}

func (refs *rangeRegistry) splitText(left, right dom.Node, offset int) {
	if len(*refs) == 0 {
		return
	}
	parent, index := right.Parent(), indexInParent(right)
	refs.adjust(func(p boundary) boundary {
		switch {
		case p.node == left && p.offset > offset:
			return boundary{node: right, offset: p.offset - offset}
		case p.node == parent && p.offset == index:
			p.offset++
		}

		return p
	})
}

func (refs *rangeRegistry) mergeText(left, right dom.Node, length int) {
	if len(*refs) == 0 {
		return
	}
	parent, index := right.Parent(), indexInParent(right)
	refs.adjust(func(p boundary) boundary {
		switch {
		case p.node == right:
			return boundary{node: left, offset: length + p.offset}
		case p.node == parent && p.offset == index:
			return boundary{node: left, offset: length}
		default:
			return p
		}
	})
}

func (refs *rangeRegistry) clampText(node dom.Node, data string) {
	if len(*refs) == 0 {
		return
	}
	length := utf8.RuneCountInString(data)
	refs.adjust(func(p boundary) boundary {
		if p.node == node {
			p.offset = min(p.offset, length)
		}

		return p
	})
}

func (refs *rangeRegistry) deleteText(node dom.Node, start, end int) {
	refs.adjust(func(p boundary) boundary {
		if p.node == node && p.offset > start {
			p.offset -= min(p.offset, end) - start
		}

		return p
	})
}
