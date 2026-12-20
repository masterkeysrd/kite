package gfx

import (
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/text"
)

// Document is the root of the engine's DOM tree.
type Document = dom.Document

// Key describes keyboard input, including its code, modifiers, and text.
type Key = key.Key

// Point is a position in logical coordinates.
type Point = geom.Point

// Size is a width and height in logical units.
type Size = geom.Size

// Rect is an axis-aligned rectangle in logical coordinates.
type Rect = geom.Rect

// Edges holds the inset on each side of a rectangle.
type Edges = geom.Edges

// Clipboard is the W3C asynchronous clipboard of one window or panel.
type Clipboard = clipboard.Clipboard

// ClipboardProvider is the raw system clipboard the app shares across its
// windows and panels.
type ClipboardProvider = clipboard.Provider

// ColorScheme is the host's preferred background appearance.
type ColorScheme = theme.Scheme

// The color schemes a host can report.
const (
	// ColorSchemeUnknown means the host did not report a preference.
	ColorSchemeUnknown = theme.SchemeUnknown
	// ColorSchemeDark means the host prefers a dark appearance.
	ColorSchemeDark = theme.SchemeDark
	// ColorSchemeLight means the host prefers a light appearance.
	ColorSchemeLight = theme.SchemeLight
)

// Theme captures the host's OS appearance, app-level color-scheme override,
// resolved effective scheme, system accent color, and accessibility flags.
type Theme = theme.Theme

// Preference selects whether an app follows the OS appearance or forces light or dark mode.
type Preference = theme.Preference

const (
	// PreferenceSystem follows the operating system's current appearance.
	PreferenceSystem = theme.PreferenceSystem
	// PreferenceLight forces light mode regardless of the OS appearance.
	PreferenceLight = theme.PreferenceLight
	// PreferenceDark forces dark mode regardless of the OS appearance.
	PreferenceDark = theme.PreferenceDark
)

// Backdrop identifies a semantic native translucent window or panel material.
type Backdrop = theme.Backdrop

const (
	// BackdropOpaque uses a standard opaque window surface.
	BackdropOpaque = theme.BackdropOpaque
	// BackdropTransparent requests a see-through window without a material:
	// the desktop shows unfiltered wherever content paints nothing.
	BackdropTransparent = theme.BackdropTransparent
	// BackdropPanel requests a popover/utility panel backdrop (macOS Popover, Win11 Acrylic, KDE blur).
	BackdropPanel = theme.BackdropPanel
	// BackdropWindow requests a primary window backdrop (macOS UnderWindowBackground, Win11 Mica, KDE blur).
	BackdropWindow = theme.BackdropWindow
	// BackdropSidebar requests a sidebar backdrop (macOS Sidebar, Win11 Mica Alt, KDE blur).
	BackdropSidebar = theme.BackdropSidebar
)

// ThemeEvent reports a change to the resolved [Theme].
type ThemeEvent = event.ThemeEvent

// BackdropEvent reports a change in whether a native translucent backdrop is active.
type BackdropEvent = event.BackdropEvent

// KeyEvent reports a key press, key down, or key up.
type KeyEvent = event.KeyEvent

// MouseEvent reports mouse movement, button activity, or a click.
type MouseEvent = event.MouseEvent

// PointerEvent reports pointer activity and precedes its compatibility
// [MouseEvent].
type PointerEvent = event.PointerEvent

// PointerType names the kind of device behind a [PointerEvent].
type PointerType = event.PointerType

// DragEvent reports a step of an HTML drag-and-drop operation.
type DragEvent = event.DragEvent

// WheelEvent reports scroll wheel input.
type WheelEvent = event.WheelEvent

// FocusEvent reports that an element gained or lost keyboard focus.
type FocusEvent = event.FocusEvent

// InputEvent reports each user edit to a text control's value.
type InputEvent = event.InputEvent

// ChangeEvent reports a change to a control's value.
type ChangeEvent = event.ChangeEvent

// ScrollEvent reports a change to an element's scroll offset.
type ScrollEvent = event.ScrollEvent

// ClipboardEvent represents a copy, cut, or paste operation.
type ClipboardEvent = event.ClipboardEvent

// VisibilityEvent reports a change to the host window or panel visibility.
type VisibilityEvent = event.VisibilityEvent

// Menu is a declarative tree of menu items.
type Menu = menu.Menu

// MenuItem represents a single entry in a [Menu].
type MenuItem = menu.Item

// MenuIcon describes a menu or tray icon backed by a decoded image.
type MenuIcon = menu.Icon

// Presentation says who handles a window-chrome slot such as the context
// menu: the OS ([PresentNative]) or Kite ([PresentManaged]). What a managed
// slot looks like is decided by a renderer, never by configuration.
type Presentation = backend.Presentation

// Supported [Presentation] values.
const (
	// PresentAuto lets Traits and Caps decide: native where the platform
	// convention and backend support it, managed elsewhere. Providing a
	// renderer resolves Auto to managed.
	PresentAuto = backend.PresentAuto
	// PresentNative lets the OS draw and handle the slot. It falls back to
	// managed where the backend has no native support.
	PresentNative = backend.PresentNative
	// PresentManaged lets Kite handle the slot, drawn by a renderer or by
	// the built-in look.
	PresentManaged = backend.PresentManaged
)

// ContextMenuConfig configures how a window presents context menus. It is
// data only: the renderer that draws managed menus is passed to the trigger.
type ContextMenuConfig struct {
	// PopupSurface overrides the window default for managed context menus.
	PopupSurface PopupSurface
	// Presentation selects who handles context menus.
	Presentation Presentation
}

// Tray is the port-neutral contract for a system tray / status bar item.
type Tray = tray.Tray

// TrayIcon describes a tray icon backed by a decoded image.
type TrayIcon = tray.Icon

// TrayClickEvent describes a user click on a system tray icon.
type TrayClickEvent = tray.ClickEvent

// FontRegistry stores font faces and resolves them by family, weight, and italic style.
type FontRegistry = text.FontRegistry

// FontID identifies a font face within its [FontRegistry].
type FontID = text.FontID

// NewFontRegistry returns a registry preloaded with the Go sans-serif and monospace fonts.
func NewFontRegistry() *FontRegistry {
	return text.NewFontRegistry()
}

func NewSystemFontRegistry() *FontRegistry {
	return text.NewSystemFontRegistry()
}
