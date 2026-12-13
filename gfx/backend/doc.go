// Package backend defines the contracts between the GFX engine and a native
// windowing backend: the [Backend] and [Window] interfaces a backend
// implements, the [RawEvent] stream it feeds, creation options
// ([StartOptions], [WindowOptions]), and the optional capability interfaces a
// window can implement (resize, whole-window fade, title bar, IME, menus, and
// so on). Windows are created hidden; [Window.Show] makes them visible.
//
// Each window posts frame snapshots and show/hide transitions separately.
// Complete occlusion is an independent, optional signal.
//
// Three kinds of goroutine take part, like the threads of a browser:
//
//   - The main thread is the app loop. It calls [Backend.PollEvents], which
//     waits for the OS and returns only app events ([RawQuitRequestEvent],
//     [RawDisplayLostEvent], [RawTraySupportEvent]). It also calls every
//     Backend and Window method except the ones listed below: creating,
//     showing, hiding and closing windows, cursor, title, trays.
//   - One host goroutine per window handles that window's events, runs the
//     document work and records each frame with [Window.BeginFrame] and
//     [Window.EndFrame]. It is the only caller of those two methods and sets
//     each frame's viewport from the size of the last [RawResizeEvent];
//     [Window.Size] stays a main-thread method.
//   - One GPU goroutine per backend, owned by the backend, is the only code
//     that touches the GPU driver. It takes the ended frames of every window
//     from one FIFO queue, applies their texture definitions, then draws and
//     presents them. Drivers need no thread safety of their own.
//
// Every event of a window (input, resizes, focus, visibility, close requests,
// window state, capability changes, frame tokens) goes to the [Inbox]
// passed to [Backend.CreateWindow]. The backend calls [Inbox.Post] on the
// platform thread, inside OS callbacks and modal loops (Win32 move and
// resize, macOS live resize, menu tracking) included. A window issues a
// [RawBeginFrameEvent] on open, on a remap without a retained frame, for a
// bounded retry of [ErrFrameNotShown], or when a refresh and a free
// surface are available. Post never blocks. A stalled main thread
// never stops the other windows from handling events and drawing. A close
// request is only a request: the window stays open until the app calls
// [Window.Close]. [Backend.Wake] ends a PollEvents wait early and is
// safe from any goroutine. Posting to an Inbox
// does not wake PollEvents.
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
// the GFX counterpart of the terminal's cell buffer. The app caches immutable
// glyph and image pixels. Each window records [Surface.DefineTexture]
// before its first draw by [TextureID]. The device owns texture placement.
// Retained and discarded lists still define textures. A window hands out the surface of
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
// The app is built from a backend ([Backend.Traits] reports its conventions and
// [Backend.Close] releases it), so the choice of backend belongs to the
// program: the skyglow subpackage is the native backend for macOS, Windows
// and Linux, and the web subpackage runs in a browser. The OS-specific
// windowing code lives under internal/gfx/platform.
package backend
