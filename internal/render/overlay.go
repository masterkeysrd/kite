package render

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

// Overlay represents an anchored overlay render object.
type Overlay struct {
	Box
	config dom.AnchoredOverlay
	bounds func(dom.Node) (layout.Rect, bool)
}

var _ Object = (*Overlay)(nil)
var _ layout.OverlayLever = (*Overlay)(nil)

// NewOverlay creates a render object that reads the current logical configuration at layout time.
func NewOverlay(node dom.AnchoredOverlay, bounds func(dom.Node) (layout.Rect, bool)) *Overlay {
	o := &Overlay{config: node, bounds: bounds}
	o.Init(o, node, internaldom.Outer(node))
	o.layoutStyle.Display = layout.DisplayInlineBlock
	return o
}

func (o *Overlay) AnchorBounds() (layout.Rect, bool) { return o.bounds(o.config.Anchor()) }
func (o *Overlay) Placement() geom.Placement         { return o.config.Placement() }
func (o *Overlay) Flip() bool                        { return o.config.Flip() }
