// Package popup presents menu levels in floating OS popup windows for the GPU
// port. Popup document loops schedule native window closes in depth order,
// with the owning window closing last.
//
// Every window owns one [Host], the way a browser page owns its dropdowns and
// context menus. The host runs the menu stack on the loop of its window: open
// levels, keyboard navigation and dismissal are plain logic there. Each level
// that needs a native popup is an ordinary child window with a loop of its
// own, opened the way every window opens, so it keeps drawing while an OS
// modal loop stalls the app thread. Input in a popup is handled on its own
// loop and reaches the stack through the window's loop; keys arrive in the
// window itself, because popups never take focus.
//
// The stack never waits for a popup's loop. It queues messages that the popup
// runs in order once its window exists: build the level, update a row, report a
// row's rectangle, hide. The popup builds its face, measures and mounts on its
// own loop and answers through the window's loop. A popup window is created
// hidden and positioned and shown only after the first frame drawn with the
// mounted content ended, so it never appears empty or with the previous menu.
// That frame is dropped by the backend, because a window takes frames only
// while shown, and showing the window posts an expose event that repaints it.
// Whether a level draws its own drop shadow, and so asks for a see-through
// window, is decided from the platform traits when the level is requested,
// before its window exists, and never changes.
//
// Native calls (create, position, show, hide, close) go to the app thread
// without waiting. What the stack needs to know afterwards comes back as
// events in the popup's inbox or is decided by the stack itself; a popup that
// cannot be placed closes the stack. Closing a window closes its stack and its
// popup windows first, deepest level first.
//
// The package lives apart from package shell because it drives engines, which
// themselves depend on shell. The owning window supplies what a popup needs
// through [Parent]: traits, fonts, the glyph atlas shared until textures move
// to the GPU goroutine, and the two calls to the app thread.
package popup
