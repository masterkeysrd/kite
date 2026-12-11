// Package backend defines the contracts between the GFX engine and a native
// windowing backend: the [App] and [Window] interfaces a backend implements,
// the [Handler] callbacks it drives, creation options ([AppOptions],
// [WindowOptions]), and the optional capability targets a window can
// implement (resize, opacity, title bar, IME, menus, and so on).
//
// A window reports which optional features it supports as a [Caps] set
// ([CapsOf], [CapsReporter]); shared code reads [Caps] and [Traits] (OS
// behaviour conventions) instead of branching on the operating system.
// [Environment] is the snapshot of process environment variables that backends
// receive instead of reading the environment themselves.
//
// Call all window methods except Wake on the main UI thread, and keep that
// thread through Run. The native implementations and the code that selects
// one for the running OS live under internal/gfx/platform.
package backend
