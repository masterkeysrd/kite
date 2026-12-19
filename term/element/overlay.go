package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

type OverlayElement struct {
	elementBase[OverlayElement]
	config OverlayConfig
}

type OverlayConfig struct {
	Anchor    dom.Element
	ZIndex    int
	Placement geom.Placement
	Flip      bool
}

var _ Element = (*OverlayElement)(nil)
var _ dom.AnchoredOverlay = (*OverlayElement)(nil)
var _ dom.Lifecycle = (*OverlayElement)(nil)

func NewOverlay(doc dom.Document, anchor dom.Element, children ...any) *OverlayElement {
	o := &OverlayElement{config: OverlayConfig{Anchor: anchor}}
	o.initBase(
		doc.CreateElement("overlay", o),
		o,
		elementStyles{Default: &displayInlineBlockStyle},
	)
	processChildren(o, children)
	return o
}

func Overlay(anchor dom.Element, children ...any) *OverlayElement {
	return NewOverlay(orphanDocument, anchor, children...)
}

func (o *OverlayElement) syncConfig() {
	if doc := o.OwnerDocument(); doc != nil && o.IsConnected() {
		doc.ShowOverlay(o, o.config.ZIndex)
	}
	if d := internaldom.AsDirty(o); d != nil {
		d.MarkNeedsSync()
	}
}

// SetConfig updates the overlay element's configuration.
func (o *OverlayElement) SetConfig(config OverlayConfig) *OverlayElement {
	o.assertMutable()
	o.config = config
	o.syncConfig()
	return o
}

// WithAnchor sets the anchor element for positioning the overlay.
func (o *OverlayElement) WithAnchor(a dom.Element) *OverlayElement {
	o.assertMutable()
	o.config.Anchor = a
	o.syncConfig()
	return o
}

// WithPlacement sets the preferred placement relative to the anchor.
func (o *OverlayElement) WithPlacement(p geom.Placement) *OverlayElement {
	o.assertMutable()
	o.config.Placement = p
	o.syncConfig()
	return o
}

// WithFlip configures whether the overlay flips when overflowing the viewport.
func (o *OverlayElement) WithFlip(flip bool) *OverlayElement {
	o.assertMutable()
	o.config.Flip = flip
	o.syncConfig()
	return o
}

// WithZIndex sets the overlay's top-layer z-index.
func (o *OverlayElement) WithZIndex(zIndex int) *OverlayElement {
	o.assertMutable()
	o.config.ZIndex = zIndex
	o.syncConfig()
	return o
}

func (o *OverlayElement) Anchor() dom.Node          { return o.config.Anchor }
func (o *OverlayElement) ZIndex() int               { return o.config.ZIndex }
func (o *OverlayElement) Placement() geom.Placement { return o.config.Placement }
func (o *OverlayElement) Flip() bool                { return o.config.Flip }

// OnConnected implements dom.Lifecycle.
func (o *OverlayElement) OnConnected() {
	if doc := o.OwnerDocument(); doc != nil {
		doc.ShowOverlay(o, o.config.ZIndex)
	}
	o.elementBase.OnConnected()
}

// OnDisconnected implements dom.Lifecycle.
func (o *OverlayElement) OnDisconnected() {
	o.elementBase.OnDisconnected()
	if doc := o.OwnerDocument(); doc != nil {
		doc.HideOverlay(o)
	}
}
