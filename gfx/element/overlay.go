package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// OverlayElement displays its children in the document's overlay stack while connected.
type OverlayElement struct {
	elementBase[OverlayElement]
	config OverlayConfig
}

// OverlayConfig controls how an overlay is positioned and stacked.
type OverlayConfig struct {
	// Anchor is the element used as the reference for placement.
	Anchor dom.Element
	// ZIndex controls stacking order; higher values appear above lower ones.
	ZIndex int
	// Placement is the preferred position relative to Anchor.
	Placement geom.Placement
	// Flip allows placement on the opposite side if the preferred side lacks space.
	Flip bool
}

var _ Element = (*OverlayElement)(nil)
var _ dom.AnchoredOverlay = (*OverlayElement)(nil)
var _ dom.Lifecycle = (*OverlayElement)(nil)

// NewOverlay creates a detached overlay in doc with the given children.
func NewOverlay(doc dom.Document, children ...any) *OverlayElement {
	o := &OverlayElement{}
	o.initBase(
		doc.CreateElement("overlay", o),
		o,
		elementStyles{Default: &displayInlineBlockStyle},
	)
	processChildren(o, children)
	return o
}

// Overlay creates a detached overlay with the given children.
func Overlay(children ...any) *OverlayElement {
	return NewOverlay(orphanDocument, children...)
}

func (o *OverlayElement) syncConfig() {
	if doc := o.OwnerDocument(); doc != nil && o.IsConnected() {
		doc.ShowOverlay(o, o.config.ZIndex)
	}
	if d := internaldom.AsDirty(o); d != nil {
		d.MarkNeedsSync()
	}
}

// SetConfig replaces all placement and stacking settings and returns the overlay.
func (o *OverlayElement) SetConfig(config OverlayConfig) *OverlayElement {
	o.assertMutable()
	o.config = config
	o.syncConfig()
	return o
}

// WithAnchor sets the placement reference and returns the overlay.
func (o *OverlayElement) WithAnchor(a dom.Element) *OverlayElement {
	o.assertMutable()
	o.config.Anchor = a
	o.syncConfig()
	return o
}

// WithPlacement sets the preferred position relative to the anchor and returns the overlay.
func (o *OverlayElement) WithPlacement(p geom.Placement) *OverlayElement {
	o.assertMutable()
	o.config.Placement = p
	o.syncConfig()
	return o
}

// WithFlip sets whether placement may flip to the opposite side and returns the overlay.
func (o *OverlayElement) WithFlip(flip bool) *OverlayElement {
	o.assertMutable()
	o.config.Flip = flip
	o.syncConfig()
	return o
}

// WithZIndex sets the stacking order and returns the overlay.
func (o *OverlayElement) WithZIndex(zIndex int) *OverlayElement {
	o.assertMutable()
	o.config.ZIndex = zIndex
	o.syncConfig()
	return o
}

// Anchor returns the node used as the placement reference, or nil if unset.
func (o *OverlayElement) Anchor() dom.Node {
	return o.config.Anchor
}

// ZIndex returns the overlay's stacking order.
func (o *OverlayElement) ZIndex() int {
	return o.config.ZIndex
}

// Placement returns the preferred position relative to the anchor.
func (o *OverlayElement) Placement() geom.Placement {
	return o.config.Placement
}

// Flip reports whether placement may flip to the opposite side of the anchor.
func (o *OverlayElement) Flip() bool {
	return o.config.Flip
}

// OnConnected registers the overlay with its document at the configured stacking order.
func (o *OverlayElement) OnConnected() {
	if doc := o.OwnerDocument(); doc != nil {
		doc.ShowOverlay(o, o.config.ZIndex)
	}
}

// OnDisconnected removes the overlay from its document's overlay stack.
func (o *OverlayElement) OnDisconnected() {
	if doc := o.OwnerDocument(); doc != nil {
		doc.HideOverlay(o)
	}
}
