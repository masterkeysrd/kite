package text

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

// CaretLayout extends document geometry with text queries on the document loop.
type CaretLayout interface {
	dom.Layout

	// GetScrolledAbsoluteBounds returns the scrolled border box and ancestor
	// clip in logical units on the document loop, or false without layout.
	GetScrolledAbsoluteBounds(dom.Node) (geom.Rect, geom.Rect, bool)
	// GetCaretPosition returns the content-relative coordinates (relative to
	// the content box origin) for the given rune offset in the node.
	GetCaretPosition(n dom.Node, offset int) (geom.Point, bool)

	// MoveCursorVertically returns the new rune offset after moving up (delta < 0)
	// or down (delta > 0) from the content-relative position.
	MoveCursorVertically(n dom.Node, offset, delta int, pos geom.Point) int

	// ByteOffsetAtPoint returns the byte offset within the node at the given
	// content-relative coordinates.
	ByteOffsetAtPoint(n dom.Node, x, y float32) int
	// LayoutVersion identifies the last committed frame.
	LayoutVersion() uint64
}

// CaretLayoutOf returns the document's text queries, or nil if unavailable.
func CaretLayoutOf(layout dom.Layout) CaretLayout {
	caret, _ := layout.(CaretLayout)
	return caret
}
