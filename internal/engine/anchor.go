package engine

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

// anchorBoundsFor returns the layout-time lookup of the bounds a top-layer
// element positions against.
func (p *Pipeline[S, C, Surf]) anchorBoundsFor(el dom.Element) func() (layout.Rect, bool) {
	return func() (layout.Rect, bool) {
		anchor := p.resolveAnchor(el)
		if anchor == nil {
			return layout.Rect{}, false
		}

		return p.layout.LayoutBounds(anchor)
	}
}

// resolveAnchor finds the element el is anchored to: the connected element
// whose anchor-name equals el's position-anchor, or else the element that
// invoked the popover.
func (p *Pipeline[S, C, Surf]) resolveAnchor(el dom.Element) dom.Element {
	if p.AnchorNames != nil {
		if ro := p.RenderObject(el); ro != nil {
			if _, name := p.AnchorNames(ro); name != "" {
				return p.findAnchorNamed(name, el)
			}
		}
	}

	return internaldom.PopoverSource(el)
}

// findAnchorNamed returns the first rendered element in tree order other than
// self whose computed anchor-name is name.
func (p *Pipeline[S, C, Surf]) findAnchorNamed(name string, self dom.Element) dom.Element {
	if found := p.searchAnchor(p.View, name, self); found != nil {
		return found
	}

	for overlay := range internaldom.TopLayer(p.Document) {
		if overlay == self {
			continue
		}

		if ro := p.RenderObject(overlay); ro != nil {
			if found := p.searchAnchor(ro, name, self); found != nil {
				return found
			}
		}
	}

	return nil
}

// searchAnchor walks the render subtree at ro in tree order.
func (p *Pipeline[S, C, Surf]) searchAnchor(
	ro render.Object,
	name string,
	self dom.Element,
) dom.Element {
	if el, ok := ro.LogicalNode().(dom.Element); ok && el != self {
		if declared, _ := p.AnchorNames(ro); declared == name {
			return el
		}
	}

	for child := ro.FirstChild(); child != nil; child = child.NextSibling() {
		if found := p.searchAnchor(child, name, self); found != nil {
			return found
		}
	}

	return nil
}
