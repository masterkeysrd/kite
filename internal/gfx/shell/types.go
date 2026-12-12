package shell

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// ItemState is the bitmask of states a menu row can be in.
type ItemState uint8

// The states an [ItemProps] can carry.
const (
	// ItemHighlighted marks the row under the pointer or the keyboard.
	ItemHighlighted ItemState = 1 << iota
	// ItemPressed marks a row while a pointer button is held on it.
	ItemPressed
	// ItemOpen marks a submenu row whose submenu is showing.
	ItemOpen
	// ItemDisabled marks a row that cannot be activated.
	ItemDisabled
	// ItemChecked marks a checked check or radio row.
	ItemChecked
)

// Has reports whether every state in f is set.
func (s ItemState) Has(f ItemState) bool { return s&f == f }

// Env is what a renderer needs to build elements and style them from the
// theme: the document the elements belong to, the platform conventions and
// the resolved theme of the surface showing the menu.
type Env struct {
	Document dom.Document
	Traits   backend.Traits
	Theme    theme.Theme
	// MaterialActive reports whether a native material (Panel, Window or
	// Sidebar) shows behind the surface. Chrome then clears its background
	// to let it through; a see-through window without a material does not.
	MaterialActive bool
	// Viewport is the size of the surface hosting Document.
	Viewport geom.Size
}

// Columns describes which optional columns any row of one menu level shows,
// so every row reserves the same space.
type Columns struct {
	Checks        bool
	Icons         bool
	Submenus      bool
	ShortcutWidth float32
	RightWidth    float32
}

// ColumnsOf computes the [Columns] of a menu level. measure, when not nil,
// returns the width of a string at a font size in the surface's fonts; it is
// used to size the shortcut column so every row lines up.
func ColumnsOf(m menu.Menu, shortcutOS string, measure func(string, float32) float32) Columns {
	return Columns{
		Checks:        HasChecks(m),
		Icons:         HasIcons(m),
		Submenus:      HasSubmenus(m),
		ShortcutWidth: ShortcutColumnWidth(m, shortcutOS, measure),
		RightWidth:    RightColumnWidth(m, shortcutOS, measure),
	}
}

// FaceProps describes one menu level to a [Renderer].
type FaceProps struct {
	// Items are the items of this level only.
	Items []menu.Item
	// Level is 0 for the root menu and 1 or more for submenus.
	Level int
	// MaxHeight is the height the face may use before it scrolls; zero means
	// no limit.
	MaxHeight float32
	// Shadow asks the face to draw its own drop shadow, because the surface
	// has no OS shadow.
	Shadow bool
	// Env is the environment of the surface showing the face.
	Env Env
	// Columns are the optional columns shared by every row of the level.
	Columns Columns
	// Controller drives the level. Faces build rows through it.
	Controller Controller
}

// ItemProps describes one row to a [Renderer].
type ItemProps struct {
	// Item is the menu item, including kind, label, icon and submenu.
	Item menu.Item
	// Index is the position of the item in its level.
	Index int
	// Shortcut is the shortcut label, already formatted for the OS.
	Shortcut string
	// Level is 0 for the root menu and 1 or more for submenus.
	Level int
	// State is the row's current state.
	State ItemState
	// Env is the environment of the surface showing the row.
	Env Env
	// Columns are the optional columns shared by every row of the level.
	Columns Columns
	// Controller drives the level.
	Controller Controller
}

// Renderer draws menu levels and rows. Embed a default renderer to override
// only some methods; defaults reach each other through the [Controller] so
// overrides take effect.
type Renderer interface {
	// CreateFace builds one whole level.
	CreateFace(p FaceProps) dom.Element
	// UpdateFace refreshes a level after its props changed.
	UpdateFace(el dom.Element, p FaceProps)
	// CreateItem builds one row.
	CreateItem(p ItemProps) dom.Element
	// UpdateItem restyles a row after its state changed.
	UpdateItem(el dom.Element, p ItemProps)
}

// Controller is the handle a renderer gets for one menu level. It dispatches
// to the renderer the app passed, never to the default one, and binds rows to
// the behaviour the shell owns.
type Controller interface {
	// ItemProps returns the props of row i.
	ItemProps(i int) ItemProps
	// CreateItem builds row i through the outer renderer and binds it.
	CreateItem(i int) dom.Element
	// BindItem wires hover, click and the accessibility role of row el to
	// item i. Renderers that build rows themselves call it for every row.
	BindItem(el dom.Element, i int)
}

// Placement names where a popup opens relative to its anchor.
type Placement uint8

// The placements a popup supports. The zero value is [PlaceAuto].
const (
	// PlaceAuto opens at the anchor origin: a pointer position for context
	// menus, below the anchor start for triggers.
	PlaceAuto Placement = iota
	// PlaceBelow centres the popup under the anchor.
	PlaceBelow
	// PlaceBelowStart aligns the popup start with the anchor start.
	PlaceBelowStart
	// PlaceBelowEnd aligns the popup end with the anchor end.
	PlaceBelowEnd
	// PlaceRight opens beside the anchor, as submenus do.
	PlaceRight
)

// Options configure how a menu opens. The zero value uses the built-in look
// and the placement the opener picks.
type Options struct {
	// Renderer draws the menu. Nil means the built-in look.
	Renderer Renderer
	// Placement is where the root level opens relative to its anchor.
	Placement Placement
	// Anchor is the rectangle the root level opens from, in window client
	// coordinates. The zero rectangle means the pointer position passed to
	// the opener.
	Anchor geom.Rect
	// Owner identifies who opened the menu, typically the trigger element.
	// The engine reports it while the menu shows, so triggers can toggle and
	// report IsOpen for OS popups and overlays alike.
	Owner any
	// OnClose runs once when the whole menu closes, whatever closed it.
	OnClose func()
	// OnSibling runs when the user presses left or right on the root level
	// with no submenu to enter, with -1 for previous and +1 for next. Menu
	// bars use it to move between top-level menus.
	OnSibling func(delta int)
}

// Surface is where one menu level is shown: an OS popup window or an overlay
// in the owner document. The document of a surface belongs to a loop of its
// own, which is the stack's loop for an overlay and the popup window's loop
// for a popup; the stack never touches it, it sends messages with
// [Surface.Async] and [Surface.Hide], and what happens there reaches the stack
// through [Presenter.Post].
type Surface interface {
	// Env returns the environment elements of this surface are built in. It
	// must run on the surface's loop, inside [Surface.Async].
	Env() Env
	// ClientShadow reports that faces must draw their own shadow. It is decided
	// before the surface exists and never changes, so any goroutine may call
	// it.
	ClientShadow() bool
	// Show mounts face as the level's content, measures, positions and shows
	// it. anchor is in the coordinate space of the previous level (or of the
	// owner window for level 0). It must run on the surface's loop, inside
	// [Surface.Async], and reports false when the level cannot be shown.
	Show(face dom.Element, anchor geom.Rect, p Placement) bool
	// Hide removes the level from view. It never waits and runs in order with
	// the work queued by [Surface.Async].
	Hide()
	// Async queues fn on the loop that owns the surface's document and
	// returns at once. Work queued by Async and Hide runs in order.
	Async(fn func())
}

// TextMeasurer is implemented by surfaces that can measure text with the
// fonts their document renders with. It must run on the surface's loop.
// Surfaces that cannot measure size their shortcut column from a built-in
// estimate, which can be narrower than the real text.
type TextMeasurer interface {
	// MeasureText returns the advance width of s, in logical px, at
	// fontSize in the default font.
	MeasureText(s string, fontSize float32) float32
}

// Presenter provides the surfaces of a menu stack.
type Presenter interface {
	// Surface returns the surface of level depth.
	Surface(depth int) (Surface, bool)
	// Activate runs the callback of an activated item.
	Activate(fn func())
	// Post runs fn later on the stack's loop, the loop of the window that owns
	// the menu. It is safe from any goroutine.
	Post(fn func())
	// Reveal is called after the levels above depth closed, so the surface
	// of depth can take keyboard focus back.
	Reveal(depth int)
}
