package chrome

import "github.com/masterkeysrd/kite/internal/gfx/shell"

// MenuRenderer draws menu levels and rows. CreateFace builds one level,
// CreateItem builds one row, and the Update methods restyle them when their
// props change. Kite calls the same renderer again for every submenu. Embed
// [DefaultMenuRenderer] and override only the methods that should differ.
type MenuRenderer = shell.Renderer

// MenuFaceProps describes one menu level to a [MenuRenderer]: its items,
// its level (0 for the root menu), the environment to build elements in and
// the [MenuController] that builds rows.
type MenuFaceProps = shell.FaceProps

// MenuItemProps describes one row to a [MenuRenderer]: the menu item, the
// shortcut label formatted for the OS, the row state and the shared columns.
type MenuItemProps = shell.ItemProps

// MenuItemState is a bitmask of the states a menu row can be in.
type MenuItemState = shell.ItemState

// The states a [MenuItemState] can carry.
const (
	// MenuItemHighlighted marks the row under the pointer or the keyboard.
	MenuItemHighlighted = shell.ItemHighlighted
	// MenuItemPressed marks a row while a pointer button is held on it.
	MenuItemPressed = shell.ItemPressed
	// MenuItemOpen marks a submenu row whose submenu is showing.
	MenuItemOpen = shell.ItemOpen
	// MenuItemDisabled marks a row that cannot be activated.
	MenuItemDisabled = shell.ItemDisabled
	// MenuItemChecked marks a checked check or radio row.
	MenuItemChecked = shell.ItemChecked
)

// MenuController is the handle a renderer receives for one menu level. It
// builds and binds rows through the renderer the app passed, so overrides
// take effect even when a default method does the building.
type MenuController = shell.Controller

// MenuEnv carries what a renderer needs to build and style elements: the
// document, the platform conventions, the resolved theme and the viewport.
type MenuEnv = shell.Env

// MenuColumns lists the optional columns (check, icon, submenu arrow,
// shortcut) that rows of one level reserve space for.
type MenuColumns = shell.Columns

// Placement names where a popup opens relative to its anchor.
type Placement = shell.Placement

// The placements a popup supports. The zero value is [PlaceAuto].
const (
	// PlaceAuto opens at the pointer for context menus and below the
	// anchor start for triggers.
	PlaceAuto = shell.PlaceAuto
	// PlaceBelow centres the popup under the anchor.
	PlaceBelow = shell.PlaceBelow
	// PlaceBelowStart aligns the popup start with the anchor start.
	PlaceBelowStart = shell.PlaceBelowStart
	// PlaceBelowEnd aligns the popup end with the anchor end.
	PlaceBelowEnd = shell.PlaceBelowEnd
	// PlaceRight opens beside the anchor, as submenus do.
	PlaceRight = shell.PlaceRight
)
