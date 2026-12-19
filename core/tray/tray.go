package tray

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
)

// Icon is an alias for [menu.Icon] used by tray items.
type Icon = menu.Icon

// ClickEvent describes a user click on a system tray icon.
// When HasAnchor is true, Anchor carries the screen-space bounds of the tray icon.
type ClickEvent struct {
	Button    mouse.Button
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
