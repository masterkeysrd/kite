package dom

import "github.com/masterkeysrd/kite/core/geom"

// ScrollLogicalPosition selects target alignment for Element.ScrollIntoView.
type ScrollLogicalPosition uint8

const (
	// ScrollLogicalAuto resolves to ScrollLogicalStart for the block axis and
	// ScrollLogicalNearest for the inline axis, the CSSOM View defaults.
	ScrollLogicalAuto ScrollLogicalPosition = iota
	// ScrollLogicalStart aligns the target's start edge with the scrollport start.
	ScrollLogicalStart
	// ScrollLogicalCenter centers the target in the scrollport.
	ScrollLogicalCenter
	// ScrollLogicalEnd aligns the target's end edge with the scrollport end.
	ScrollLogicalEnd
	// ScrollLogicalNearest scrolls the minimum distance needed to reveal the
	// target.
	ScrollLogicalNearest
)

// ScrollIntoViewOptions configures Element.ScrollIntoView. The zero value
// matches scrollIntoView({block: "start", inline: "nearest"}).
type ScrollIntoViewOptions struct {
	// Block aligns the target on the vertical axis.
	Block ScrollLogicalPosition
	// Inline aligns the target on the horizontal axis.
	Inline ScrollLogicalPosition
}

// CaretPosition describes a document caret resolved from a viewport point.
type CaretPosition struct {
	// OffsetNode is the node containing the caret.
	OffsetNode Node
	// Offset is the rune offset in a text node, or 0 for other nodes.
	Offset int
	// Rect is the caret rectangle in viewport coordinates when HasRect is set.
	Rect geom.Rect
	// HasRect reports whether Rect holds measured geometry.
	HasRect bool
}
