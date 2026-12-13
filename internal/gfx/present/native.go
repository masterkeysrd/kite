package present

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

type emitter func(backend.RawEvent)

func (e emitter) Post(raw backend.RawEvent) { e(raw) }

var _ backend.Inbox = emitter(nil)

// Native receives lifecycle changes on the platform thread.
type Native interface {
	Show()
	Hide()
	Close()
	Wake()
}

// Anchor maps windows relative to a tray anchor.
type Anchor interface {
	Native
	ShowAnchored(geom.Rect, bool)
}

// Screen maps windows at a screen position.
type Screen interface {
	Native
	ShowAtScreen(geom.Point)
}

// Child maps a popup relative to its parent.
type Child interface {
	Native
	ShowRelativeToParent(geom.Rect, float32, float32, bool) bool
}

// Placement describes the popup anchor, size and input grab.
type Placement struct {
	Rect          geom.Rect
	Width, Height float32
	Grab          bool
}

type nativeChange struct {
	chain     *Swapchain
	target    Native
	kind      Change
	anchor    Anchor
	screen    Screen
	child     Child
	pos       geom.Point
	placement Placement
	hasAnchor bool
}

type scheduled struct{ change nativeChange }

func (s scheduled) Apply() {
	s.change.chain.schedule(s.change)
	s.change.target.Wake()
}

func (n nativeChange) Apply() {
	n.chain.mu.Lock()
	closed := n.chain.closed
	n.chain.mu.Unlock()
	if closed && n.kind != Close {
		return
	}
	switch {
	case n.kind == Close:
		n.target.Close()
		n.chain.r.windows--
		return
	case n.kind == Hide:
		n.target.Hide()
	case n.child != nil:
		p := n.placement
		if !n.child.ShowRelativeToParent(p.Rect, p.Width, p.Height, p.Grab) {
			n.chain.Changed(Hide)
			return
		}
	case n.screen != nil:
		n.screen.ShowAtScreen(n.pos)
	case n.anchor != nil:
		n.anchor.ShowAnchored(n.placement.Rect, n.hasAnchor)
	default:
		n.target.Show()
	}
	if n.kind == Hide || n.chain.role != unconfigured {
		n.chain.Changed(n.kind)
	} else {
		n.chain.awaiting = true
	}
}

// NativeChange schedules a visibility change or close on the platform thread.
func (c *Swapchain) NativeChange(kind Change, target Native) {
	c.Request(kind, scheduled{nativeChange{chain: c, kind: kind, target: target}})
}

// AtScreen shows a window at a screen position when drawing permits.
func (c *Swapchain) AtScreen(target Screen, pos geom.Point) {
	c.Request(Show, scheduled{nativeChange{chain: c, target: target, screen: target, pos: pos}})
}

// AtAnchor shows a panel with the selected placement mode.
func (c *Swapchain) AtAnchor(target Anchor, anchor geom.Rect, mode AnchorMode) {
	c.Request(Show, scheduled{nativeChange{
		chain: c, target: target, anchor: target,
		placement: Placement{Rect: anchor}, hasAnchor: mode == Anchored,
	}})
}

// AnchorMode selects how a panel is placed.
type AnchorMode uint8

const (
	// Unanchored uses the platform default.
	Unanchored AnchorMode = iota
	// Anchored uses the supplied rectangle.
	Anchored
)

// Place schedules popup mapping or repositioning relative to its parent.
func (c *Swapchain) Place(target Child, p Placement) {
	c.Request(Show, scheduled{nativeChange{chain: c, target: target, child: target, placement: p}})
}

type roleState uint8

const (
	configured roleState = iota
	unconfigured
)

// RequireConfigure marks a role as unable to accept buffers on the app thread.
func (c *Swapchain) RequireConfigure() { c.role = unconfigured }

// Configured completes a pending role change after the platform acknowledges it.
func (c *Swapchain) Configured() {
	c.role = configured
	if c.awaiting {
		c.awaiting = false
		c.Changed(Show)
	}
}
