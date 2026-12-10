// Package popup presents menu levels in floating OS popup windows for the GPU
// port.
//
// [Host] implements [shell.Presenter] on top of a lazy pool of reusable
// popup windows, each with its own engine, so menus can extend beyond the
// bounds of their parent window. It lives apart from package shell because it
// drives engines, which themselves depend on shell. The owning app supplies
// shared fonts, the glyph atlas, GPU surfaces and theme syncing through
// [Services].
package popup
