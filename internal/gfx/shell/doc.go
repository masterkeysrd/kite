// Package shell holds the behaviour of window chrome for the GPU port,
// independent of how any of it looks.
//
// [Stack] is the menu controller. It owns one surface per menu level, the
// submenu hover delay, keyboard navigation (arrows, Home, End, Enter, Esc),
// type-ahead and dismissal on outside click, and it asks a [Renderer] to draw
// every level and row. Context menus use it today; menu bars and menu buttons
// will share it.
//
// A [Presenter] provides the surfaces a stack draws on. [Overlay] shows levels
// as overlays of the owner document; package popup (shell/popup) supplies a
// presenter that shows each level in an OS popup window. It lives in its own
// package because it drives engines, which themselves import shell. [Place]
// positions a popup from an anchor with named [Placement] values, flipping
// and clamping into bounds.
//
// [TitleBarBehavior] decides what presses on the empty parts of a titlebar do
// (drag, double press, right press) from the platform Traits, [Interactive]
// tells whether a press belongs to an interactive element rather than the
// bar, and [ResizeEdgeAt] finds the resize edge of a frameless window.
//
// [Palette] and the icon helpers are the geometry and ink tokens of Kite's
// built-in menu look, derived from the theme and the platform Traits.
package shell
