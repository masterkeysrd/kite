// Package backend defines the contracts between the GFX engine and a native
// windowing backend: the [Backend] and [Window] interfaces a backend
// implements, the [Event] stream it feeds, creation options ([StartOptions],
// [WindowOptions]), and the optional capability interfaces a window can
// implement (resize, whole-window fade, title bar, IME, menus, and so on).
// Windows are created hidden; [Window.Show] makes them visible.
//
// The app owns the main thread and runs the loop: it calls
// [Backend.PollEvents], which waits for the OS, and gets everything that
// happened to the windows since the last call: input, resizes, focus,
// visibility, close requests, frame completion ([RawFrameEvent]), capability
// changes and system changes such as tray support. Every [Event] carries the
// [WindowID] of its window (zero for backend-wide events), and the events of
// all windows arrive in the order the OS produced them. A close request is
// only a request: the window stays open until the app calls [Window.Close].
// [Backend.Wake] ends a wait early; it is the only method safe from any
// goroutine, and every other Backend and Window method is called on the thread
// that calls PollEvents.
//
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
// The app steps its windows' frames itself, between calls to PollEvents. The
// app is built from a backend ([Backend.Traits] reports its conventions and
// [Backend.Close] releases it), so the choice of backend belongs to the
// program: the skyglow subpackage is the native backend for macOS, Windows
// and Linux, and the web subpackage runs in a browser. The OS-specific
// windowing code lives under internal/gfx/platform.
package backend
