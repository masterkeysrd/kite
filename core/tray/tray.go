package tray

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
)

// Icon is an alias for [menu.Icon] used by tray items.
type Icon = menu.Icon

// Button identifies the mouse button involved in a tray click event.
type Button = event.MouseButton

const (
	ButtonLeft   = event.ButtonLeft
	ButtonRight  = event.ButtonRight
	ButtonMiddle = event.ButtonMiddle
)

// ClickEvent describes a user click on a system tray icon.
// When HasAnchor is true, Anchor carries the screen-space bounds of the tray icon.
type ClickEvent struct {
	Button    Button
	Anchor    geom.Rect
	HasAnchor bool
}

// Config holds initial configuration for a system tray item.
type Config struct {
	Icon    Icon
	Title   string
	Tooltip string
	Menu    menu.Menu
	OnClick func(ClickEvent)
}

// Tray is the port-neutral contract for a system tray / status bar item.
type Tray interface {
	SetIcon(Icon)
	SetTitle(string)
	SetTooltip(string)
	SetMenu(menu.Menu)
	OnClick(func(ClickEvent))
	Close() error
}
