package shell

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// Attributes the titlebar behaviour reads from elements. They are set by the
// region helpers of package chrome, never by apps.
const (
	// AttrDrag marks an element, and what it contains, as a drag region even
	// when it would otherwise count as interactive.
	AttrDrag = "kite-drag"
	// AttrNoDrag marks an element, and what it contains, as never starting a
	// window drag.
	AttrNoDrag = "kite-nodrag"
	// AttrControl marks an element as a bound window control and holds its
	// kind name.
	AttrControl = "kite-control"
)

const (
	doubleClickInterval = 400 * time.Millisecond
	doubleClickSlop     = 5
)

// WindowActions are the window operations titlebar behaviour triggers.
type WindowActions interface {
	// StartDrag begins an OS-driven window move.
	StartDrag()
	// StartResize begins an OS-driven resize along edge.
	StartResize(edge platform.ResizeEdge)
	// Minimize iconifies the window.
	Minimize()
	// ToggleMaximize maximizes or restores the window.
	ToggleMaximize()
	// Close asks the window to close.
	Close()
	// ShowWindowMenu opens the window menu at (x, y).
	ShowWindowMenu(x, y float32) bool
}

// PressTracker recognizes double presses: two presses within a short interval
// and a few points of each other.
type PressTracker struct {
	// Now returns the current time. Nil uses [time.Now].
	Now func() time.Time

	at  time.Time
	x   float32
	y   float32
	has bool
}

// Press records a press at (x, y) and reports whether it completes a double
// press. A completed double press resets the tracker, so a third press starts
// over.
func (t *PressTracker) Press(x, y float32) bool {
	now := time.Now
	if t.Now != nil {
		now = t.Now
	}
	at := now()
	if t.has && at.Sub(t.at) <= doubleClickInterval {
		dx, dy := x-t.x, y-t.y
		if dx*dx+dy*dy <= doubleClickSlop*doubleClickSlop {
			t.has = false
			return true
		}
	}
	t.has, t.at, t.x, t.y = true, at, x, y
	return false
}

// TitleBarBehavior decides what presses on the empty parts of a titlebar do.
// The conventions come from the platform Traits, never from the OS name.
type TitleBarBehavior struct {
	// Actions performs the window operations.
	Actions WindowActions
	// Traits holds the double-click and right-click conventions.
	Traits platform.Traits
	// Tracker recognizes double presses.
	Tracker PressTracker
}

// Press handles a press of button at the window point (x, y) on an empty part
// of the titlebar. It reports whether it consumed the press, in which case the
// caller prevents the default action so the drag never starts a text
// selection.
func (b *TitleBarBehavior) Press(button event.MouseButton, x, y float32) bool {
	switch button {
	case event.ButtonLeft:
		if b.Tracker.Press(x, y) {
			b.doubleClick()
			return true
		}
		b.Actions.StartDrag()
		return true
	case event.ButtonRight:
		if b.Traits.TitleBarRightClick == platform.TitleBarRightClickWindowMenu {
			b.Actions.ShowWindowMenu(x, y)
			return true
		}
	}
	return false
}

func (b *TitleBarBehavior) doubleClick() {
	switch b.Traits.TitleBarDoubleClick {
	case platform.TitleBarDoubleClickMaximize:
		b.Actions.ToggleMaximize()
	case platform.TitleBarDoubleClickMinimize:
		b.Actions.Minimize()
	}
}

// interactiveRoles are the roles of elements that handle presses themselves.
var interactiveRoles = map[string]bool{
	"button":   true,
	"link":     true,
	"menuitem": true,
	"checkbox": true,
	"switch":   true,
	"tab":      true,
	"textbox":  true,
	"combobox": true,
	"slider":   true,
}

// Interactive reports whether a press on n belongs to an interactive element
// rather than to the empty titlebar, so it must not start a window drag. It
// walks from n up to root: the nearest element that is marked [AttrDrag] makes
// the press draggable; one that is marked [AttrNoDrag] or [AttrControl], is
// focusable, or has an interactive role makes it interactive.
func Interactive(n, root dom.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if el, ok := cur.(dom.Element); ok {
			switch {
			case el.HasAttribute(AttrDrag):
				return false
			case el.HasAttribute(AttrNoDrag), el.HasAttribute(AttrControl):
				return true
			case el.IsFocusable():
				return true
			}
			if role, ok := el.Attribute("role"); ok && interactiveRoles[role] {
				return true
			}
		}
		if cur == root {
			return false
		}
	}
	return false
}

// ResizeEdgeAt returns the window edge or corner under the point (x, y) of a
// window of the given size, where border is the width of the resize strip. It
// returns [platform.ResizeEdgeNone] inside the strip's interior, outside the
// window, or when border is not positive. Corners take the corner strip of
// twice the border.
func ResizeEdgeAt(x, y, width, height, border float32) platform.ResizeEdge {
	if border <= 0 || x < 0 || y < 0 || x >= width || y >= height {
		return platform.ResizeEdgeNone
	}
	corner := border * 2
	left, right := x < border, x >= width-border
	top, bottom := y < border, y >= height-border
	nearLeft, nearRight := x < corner, x >= width-corner
	nearTop, nearBottom := y < corner, y >= height-corner
	switch {
	case top && nearLeft, left && nearTop:
		return platform.ResizeEdgeTopLeft
	case top && nearRight, right && nearTop:
		return platform.ResizeEdgeTopRight
	case bottom && nearLeft, left && nearBottom:
		return platform.ResizeEdgeBottomLeft
	case bottom && nearRight, right && nearBottom:
		return platform.ResizeEdgeBottomRight
	case top:
		return platform.ResizeEdgeTop
	case bottom:
		return platform.ResizeEdgeBottom
	case left:
		return platform.ResizeEdgeLeft
	case right:
		return platform.ResizeEdgeRight
	}
	return platform.ResizeEdgeNone
}
