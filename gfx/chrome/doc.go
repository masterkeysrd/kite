// Package chrome is the window-chrome layer of Kite's GPU port: the UI around
// a window's content, such as menus, titlebars and window controls, together
// with the renderer interfaces that let an app give that UI its own look.
//
// The package is imperative. It builds and updates DOM elements and never
// imports Kitex; the Kitex wrappers live in package gfx and only call what
// is available here. Content widgets (buttons, inputs, views) stay in
// package element.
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
// edge, for buttons and bars.
package chrome
