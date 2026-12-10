package chrome

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// TitleBarRegions is how a titlebar renderer tells Kite which parts of the
// bar do what, so Kite owns the behaviour and renderers never start drags or
// toggle the window themselves.
//
// The empty parts of a bar start a window drag. Elements that are focusable,
// have an interactive role, are marked with [TitleBarRegions.MarkNoDrag] or
// are bound with [TitleBarRegions.BindControl] never do; an element marked
// with [TitleBarRegions.MarkDrag] always does, even inside one of those.
type TitleBarRegions struct {
	bar   *TitleBar
	bound map[dom.Element]*boundControl
}

type boundControl struct {
	el      dom.Element
	kind    ControlKind
	slot    int
	hovered bool
	ctl     *controlsCtl
	subs    []event.Subscription
}

func newRegions(bar *TitleBar) *TitleBarRegions {
	return &TitleBarRegions{bar: bar, bound: map[dom.Element]*boundControl{}}
}

// MarkDrag makes el, and what it contains, a drag region.
func (r *TitleBarRegions) MarkDrag(el dom.Element) {
	el.RemoveAttribute(shell.AttrNoDrag)
	el.SetAttribute(shell.AttrDrag, "true")
}

// MarkNoDrag stops el, and what it contains, from starting a window drag.
func (r *TitleBarRegions) MarkNoDrag(el dom.Element) {
	el.RemoveAttribute(shell.AttrDrag)
	el.SetAttribute(shell.AttrNoDrag, "true")
}

// BindControl makes el the window control of kind: it performs the control's
// action when clicked, never starts a drag, and reports its rectangle to the
// backend so the OS treats it as the native control (Windows Snap Layouts
// show when the pointer rests on the maximize control). Binding an element
// again only changes its kind.
func (r *TitleBarRegions) BindControl(el dom.Element, kind ControlKind) {
	r.bind(el, kind, nil, -1)
}

func (r *TitleBarRegions) bind(el dom.Element, kind ControlKind, ctl *controlsCtl, slot int) {
	if el == nil || kind == ControlNone {
		return
	}
	if b, ok := r.bound[el]; ok {
		b.kind = kind
		el.SetAttribute(shell.AttrControl, kind.String())
		r.bar.queuePublish()
		return
	}
	b := &boundControl{el: el, kind: kind, slot: slot, ctl: ctl}
	r.bound[el] = b
	el.SetAttribute(shell.AttrControl, kind.String())
	if _, ok := el.Attribute("role"); !ok {
		el.SetAttribute("role", "button")
	}
	b.subs = []event.Subscription{
		el.AddEventListener(event.EventClick, func(ev event.Event) {
			ev.StopPropagation()
			r.bar.perform(b.kind)
		}),
		el.AddEventListener(event.EventMouseEnter, func(event.Event) { r.hover(b, true) }),
		el.AddEventListener(event.EventMouseLeave, func(event.Event) { r.hover(b, false) }),
	}
	r.bar.queuePublish()
}

func (r *TitleBarRegions) hover(b *boundControl, hovered bool) {
	if b.hovered == hovered {
		return
	}
	b.hovered = hovered
	if b.ctl != nil {
		b.ctl.refresh(b)
	}
}

// forget drops the binding of every element and cancels its handlers.
func (r *TitleBarRegions) forget() {
	for el, b := range r.bound {
		for _, s := range b.subs {
			s.Cancel()
		}
		delete(r.bound, el)
	}
}

// hitRegions returns the rectangles of the bound controls for the backend.
func (r *TitleBarRegions) hitRegions() []platform.ControlRegion {
	var out []platform.ControlRegion
	for el, b := range r.bound {
		if !el.IsConnected() {
			continue
		}
		rect, ok := el.GetBoundingClientRect()
		if !ok || rect.Size.Width <= 0 || rect.Size.Height <= 0 {
			continue
		}
		out = append(out, platform.ControlRegion{Kind: hitKind(b.kind), Rect: rect})
	}
	return out
}

func hitKind(k ControlKind) platform.ControlKind {
	switch k {
	case ControlMinimize:
		return platform.ControlMinimize
	case ControlMaximize, ControlRestore:
		return platform.ControlMaximize
	case ControlClose:
		return platform.ControlClose
	}
	return platform.ControlNone
}

// controlsCtl is the [ControlsController] of one controls group.
type controlsCtl struct {
	bar     *TitleBar
	r       WindowControlsRenderer
	state   TitleBarState
	env     MenuEnv
	entries []*boundControl
}

var _ ControlsController = (*controlsCtl)(nil)

func (c *controlsCtl) Kinds() []ControlKind {
	middle := ControlMaximize
	if c.state.Maximized {
		middle = ControlRestore
	}
	return []ControlKind{ControlMinimize, middle, ControlClose}
}

func (c *controlsCtl) slotOf(kind ControlKind) int {
	switch kind {
	case ControlMinimize:
		return 0
	case ControlMaximize, ControlRestore:
		return 1
	case ControlClose:
		return 2
	}
	return -1
}

func (c *controlsCtl) props(kind ControlKind, hovered bool) WindowControlProps {
	return WindowControlProps{
		Kind:       kind,
		State:      c.state,
		Hovered:    hovered,
		Env:        c.env,
		Controller: c,
	}
}

func (c *controlsCtl) groupProps() WindowControlsProps {
	return WindowControlsProps{State: c.state, Env: c.env, Controller: c}
}

func (c *controlsCtl) CreateControl(kind ControlKind) dom.Element {
	el := c.r.CreateControl(c.props(kind, false))
	if el == nil {
		return nil
	}
	c.BindControl(el, kind)
	return el
}

func (c *controlsCtl) BindControl(el dom.Element, kind ControlKind) {
	c.bar.regions.bind(el, kind, c, c.slotOf(kind))
	b, ok := c.bar.regions.bound[el]
	if !ok {
		return
	}
	if !slices.Contains(c.entries, b) {
		c.entries = append(c.entries, b)
	}
}

func (c *controlsCtl) UpdateControls() {
	kinds := c.Kinds()
	for _, b := range c.entries {
		if b.slot < 0 || b.slot >= len(kinds) {
			continue
		}
		b.kind = kinds[b.slot]
		b.el.SetAttribute(shell.AttrControl, b.kind.String())
		c.r.UpdateControl(b.el, c.props(b.kind, b.hovered))
	}
}

func (c *controlsCtl) refresh(b *boundControl) {
	c.r.UpdateControl(b.el, c.props(b.kind, b.hovered))
}
