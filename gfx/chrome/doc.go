// Package chrome is the window-chrome layer of Kite's GPU port: the UI around
// a window's content, such as menus, titlebars and window controls, together
// with the renderer interfaces that let an app give that UI its own look.
//
// The package is imperative. It builds and updates DOM elements and never
// imports Kitex; the Kitex wrappers live in package gfx and only call what
// is available here. Content widgets (buttons, inputs, views) stay in
// package element. Chrome updates run on the owning window's document loop.
//
// # Presentation and renderers
//
// Config says who handles a slot (the OS or Kite) through a data-only
// Presentation. A renderer says what a Kite-handled slot looks like. Kite's
// built-in look is just the default renderer, written against the same
// public interfaces an app can implement.
//
// # Menus
//
// [MenuRenderer] draws one menu level (a face) and its rows. Kite owns
// everything else: opening, the popup stack, hover delay, keyboard
// navigation, type-ahead, placement and dismissal. Embed
// [DefaultMenuRenderer] and override only what should look different:
//
//	type BrandMenu struct{ chrome.DefaultMenuRenderer }
//
//	func (m *BrandMenu) CreateItem(p chrome.MenuItemProps) dom.Element {
//		// build one row
//	}
//
// Embedding is not virtual, so default methods never call each other
// directly. They go through the [MenuController] in their props, which
// dispatches to the renderer the app passed.
//
// [AttachContextMenu] opens a menu from right-click, the Menu key and
// Shift+F10 on an element. [NewMenuTrigger] opens a menu from an element's
// edge and toggles it on a second press.
//
// # Menu bar, menu button and the app menu slot
//
// [NewMenuBar] and [NewMenuButton] are plain widgets for any menu; they never
// touch the OS menu bar. [MenuBarRenderer] and [MenuButtonRenderer] draw
// them, with embeddable [DefaultMenuBarRenderer] and
// [DefaultMenuButtonRenderer]. [NewAppMenu] is the one slot that shows the
// window's registered application menu where Kite handles it: [BarForm],
// [ButtonForm] or [AutoForm] (a bar normally, a button inside a titlebar,
// found through [TitleBarClass]). It renders nothing while the OS menu bar
// shows the menu, and mounting it changes nothing globally.
//
// # Titlebar and window controls
//
// [NewTitleBar] is the slot that shows the titlebar where the window's
// TitleBarConfig gives the titlebar area to Kite. It renders nothing while the
// OS keeps its titlebar. The bar owns the behaviour: empty parts start a
// window drag, a double press and a right press follow the platform Traits,
// drawn controls act on the window and are published to the backend as
// hit-test regions (Windows Snap Layouts), and a frameless window resizes from
// its edges. Renderers only draw. [TitleBarRenderer] draws the bar frame and
// [WindowControlsRenderer] draws the controls, and is only called while the
// controls resolve to managed; [DefaultTitleBarRenderer] and
// [DefaultWindowControlsRenderer] are the embeddable built-in looks, chosen
// by Traits and theme tokens. A renderer that builds its own parts marks them
// through [TitleBarRegions]: MarkDrag, MarkNoDrag and BindControl.
package chrome
