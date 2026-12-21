package dom

import (
	"iter"
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/collections"
)

// DefaultTopLayerZIndex is the stacking order modal dialogs and popovers share
// by default, so they stack strictly by the order they entered the top layer.
const DefaultTopLayerZIndex = 1000

// topLayerEntry is one element in a document's CSS top layer.
type topLayerEntry struct {
	el     dom.Element
	zIndex int
	order  int
}

// AddTopLayer adds el to the top layer of doc, or changes its stacking order
// when it is already there. Entries stack by increasing zIndex, then by
// insertion order. Documents that are not Kite documents ignore the call.
func AddTopLayer(doc dom.Document, el dom.Element, zIndex int) {
	d, ok := doc.(*Document)
	if !ok {
		return
	}

	d.addTopLayer(el, zIndex)
}

// RemoveTopLayer removes el from the top layer of doc.
func RemoveTopLayer(doc dom.Document, el dom.Element) {
	d, ok := doc.(*Document)
	if !ok {
		return
	}

	d.removeTopLayer(el)
}

// TopLayer iterates the top layer of doc from the bottom of the stack to the
// top.
func TopLayer(doc dom.Document) iter.Seq[dom.Element] {
	d, ok := doc.(*Document)
	if !ok {
		return emptyTopLayer
	}

	return d.topLayerSeq()
}

// TopLayerCount reports how many elements are in the top layer of doc.
func TopLayerCount(doc dom.Document) int {
	d, ok := doc.(*Document)
	if !ok {
		return 0
	}

	d.assertInTask()

	return len(d.topLayer)
}

// TopLayerAt returns the i-th top-layer element, counted from the bottom of
// the stack. It avoids the iterator closure on hot frame paths.
func TopLayerAt(doc dom.Document, i int) dom.Element {
	d, ok := doc.(*Document)
	if !ok {
		return nil
	}

	d.assertInTask()

	return d.topLayer[i].el
}

// IsOverlay reports whether el is currently registered in its owner document's top layer.
func IsOverlay(el dom.Element) bool {
	if el == nil {
		return false
	}

	doc, ok := el.OwnerDocument().(*Document)
	if !ok || doc == nil {
		return false
	}

	for _, entry := range doc.topLayer {
		if entry.el == el {
			return true
		}
	}

	return false
}

var emptyTopLayer = func(yield func(dom.Element) bool) {}

func (d *Document) addTopLayer(el dom.Element, zIndex int) {
	d.assertMutable()

	for i, entry := range d.topLayer {
		if entry.el != el {
			continue
		}

		if entry.zIndex == zIndex {
			return
		}

		d.topLayer[i].zIndex = zIndex
		d.sortTopLayer()
		d.InvalidatePreorderCache()
		d.InvalidateTextNodeCache()
		d.MarkNeedsSync()

		return
	}

	d.topLayer = append(d.topLayer, topLayerEntry{
		el:     el,
		zIndex: zIndex,
		order:  d.nextOrder,
	})
	d.nextOrder++
	d.sortTopLayer()
	d.InvalidatePreorderCache()
	d.InvalidateTextNodeCache()

	if parent := el.Parent(); parent != nil {
		asBase(parent).MarkNeedsSync()
	}

	d.MarkNeedsSync()
}

func (d *Document) removeTopLayer(el dom.Element) {
	d.assertMutable()

	for i, entry := range d.topLayer {
		if entry.el != el {
			continue
		}

		d.topLayer = collections.DeleteAt(d.topLayer, i)
		d.InvalidatePreorderCache()
		d.InvalidateTextNodeCache()

		if parent := el.Parent(); parent != nil {
			asBase(parent).MarkNeedsSync()
		}

		d.MarkNeedsSync()

		return
	}
}

func (d *Document) topLayerSeq() iter.Seq[dom.Element] {
	d.assertInTask()

	if len(d.topLayer) == 0 {
		return emptyTopLayer
	}

	return func(yield func(dom.Element) bool) {
		for _, entry := range d.topLayer {
			if !yield(entry.el) {
				return
			}
		}
	}
}

func (d *Document) sortTopLayer() {
	slices.SortFunc(d.topLayer, func(a, b topLayerEntry) int {
		if a.zIndex != b.zIndex {
			return a.zIndex - b.zIndex
		}

		return a.order - b.order
	})
}
