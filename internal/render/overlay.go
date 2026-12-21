package render

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

// Overlay is the render object of a top-layer element positioned against an
// anchor.
type Overlay struct {
	Box
	anchorBounds func() (layout.Rect, bool)
}

var _ Object = (*Overlay)(nil)
var _ layout.OverlayLever = (*Overlay)(nil)

// NewAnchoredOverlay creates the render object of a top-layer element whose
// anchor comes from CSS anchor positioning. anchor runs at layout time and
// reports the anchor's bounds, or false when there is none; unless the style
// sets a position area, the overlay sits below its anchor and flips to the
// other side when it overflows.
func NewAnchoredOverlay(node dom.Node, anchor func() (layout.Rect, bool)) *Overlay {
	o := &Overlay{anchorBounds: anchor}
	o.Init(o, node, internaldom.Outer(node))
	o.layoutStyle.Display = layout.DisplayInlineBlock

	return o
}

func (o *Overlay) AnchorBounds() (layout.Rect, bool) { return o.anchorBounds() }
