package text

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

type CaretView interface {
	dom.View
	// GetCaretPosition returns the content-relative coordinates (relative to
	// the content box origin) for the given rune offset in the node.
	GetCaretPosition(n dom.Node, offset int) (geom.Point, bool)

	// MoveCursorVertically returns the new rune offset after moving up (delta < 0)
	// or down (delta > 0) from the current offset. x and y are the current
	// content-relative coordinates used for vertical tracking.
	MoveCursorVertically(n dom.Node, offset int, delta int, x, y float32) int

	// ByteOffsetAtPoint returns the byte offset within the node at the given
	// content-relative coordinates.
	ByteOffsetAtPoint(n dom.Node, x, y float32) int
	// LayoutVersion returns a monotonic version number of the layout state.
	// Incrementing this means the layout has been recomputed.
	LayoutVersion() uint64
}

func CaretViewOf(view dom.View) CaretView {
	caret, _ := view.(CaretView)
	return caret
}
