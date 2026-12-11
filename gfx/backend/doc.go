// Package backend defines the contracts between the GFX engine and a native
// windowing backend: the [Backend] and [Window] interfaces a backend
// implements, the [Handler] callbacks it drives, creation options
// ([StartOptions], [WindowOptions]), and the optional capability interfaces a
// window can implement (resize, whole-window fade, title bar, IME, menus, and
// so on). Windows are created hidden; [Window.Show] makes them visible.
// Everywhere in the package transparency is one scale: 0 (the zero value) is
// fully visible and 1 is invisible.
//
// A window reports which optional features it supports as a [Caps] set
// ([CapsOf], [CapsReporter]); shared code reads [Caps] and [Traits] (OS
// behaviour conventions) instead of branching on the operating system.
// [Environment] is the snapshot of process environment variables that backends
// receive instead of reading the environment themselves.
//
// The contract covers windowing, input and drawing. The frame format is the
// [Surface]: ordered 2D commands in logical points with a viewport and scale,
// the GFX counterpart of the terminal's cell buffer. The engine rasterizes
// glyphs and images and packs them into texture pages that it hands to
// [Backend.UploadTextures] as [TextureUpload]s. A window hands out the surface of
// each frame from [Window.BeginFrame], which returns nil when it should not
// draw now, and submits it with [Window.EndFrame]; the surface belongs to the
// app only until EndFrame. The backend creates and sizes its swapchain on the
// first frame from the surface's viewport and scale, and frees it in Close.
// How a backend stores or draws the commands is its own business; [DisplayList]
// is the standard [Surface] that records a frame for reading back with
// [DisplayList.Items], like the terminal backend's Buffer. Kite's backends pool
// them and draw them with a GPU driver; outside backends may use it too.
// Drawing never fails or panics: invalid input is dropped.
//
// The package knows nothing about the DOM or styles: every type a backend
// sees ([Color], [Cursor], [BlendMode], [CornerRadii], ...) is defined here.
//
// Call all window methods except Wake on the main UI thread, and keep that
// thread through Run. The native implementations and the code that selects
// one for the running OS live under internal/gfx/platform.
package backend
