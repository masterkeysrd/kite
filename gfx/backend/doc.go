// Package backend defines the contracts between the GFX runtime and a native
// windowing backend: the [Backend] and [Window] interfaces a backend
// implements, the [RawEvent] stream it feeds, creation options
// ([StartOptions], [WindowOptions]) and the capability set each window reports
// through [Window.Capabilities]. Windows are created hidden; [Window.Show]
// makes them visible. [Window.EndFrame] reports [FrameKept] for the first
// retained recording, [FrameSubmitted] when queued to draw and [FrameDiscarded]
// on revocation. Discarded recordings still define textures. A replacement
// token requests a repaint when the surface is available again.
// [Window.Maximize], [Window.Minimize], [Window.Restore] and [Window.SetFullscreen]
// answer asynchronously on the polling thread. [RawWindowStateEvent] reports
// the actual [DisplayState], independent of monitor geometry in [DisplayInfo].
// [Window.SetBackdrop] answers true only for an active, see-through effect.
// The backend window owns alpha: it selects its swapchain alpha mode and
// sets the native backdrop back to opaque when the GPU cannot composite
// alpha. A later loss is reported with [RawCapsChangeEvent] and
// [RawBackdropActiveEvent]; a lost GPU device is an error instead.
//
// Each window posts frame snapshots and show/hide transitions separately.
// Complete occlusion is an independent, optional signal.
//
// Four kinds of goroutine take part:
//
//   - The app loop runs tray clicks, the final quit vote and stop hooks.
//   - The main thread calls [Backend.PollEvents], which
//     waits for the OS and returns only app events ([RawQuitRequestEvent],
//     [RawDisplayLostEvent], [RawTraySupportEvent], [BackendError]). It creates hidden windows
//     and handles native commands. Except for BeginFrame and EndFrame, every
//     [Window] method accepts calls from any goroutine and never waits.
//   - One host goroutine per window handles that window's events, runs the
//     document work and records each frame with [Window.BeginFrame] and
//     [Window.EndFrame]. It is the only caller of those two methods and sets
//     each frame's viewport from the size of the last [RawResizeEvent].
//     [Window.Size] and [Window.ColorScheme] supply startup metadata on the
//     main thread. At binding and on canvas
//     changes the host calls [Window.SetCanvasColor]. The window dispatches
//     the frame fill and native background to their owners without waiting.
//   - One GPU goroutine per backend prepares and draws submitted frames.
//     Cocoa presents on the main thread without waiting for a queue lock;
//     other platforms present on the GPU goroutine.
//
// During shutdown the main thread polls until [Backend.WindowsClosed]
// confirms that all requested native closes finished. [Backend.Close] can
// then release the driver. Window callbacks run on the PollEvents thread in
// per-window call order, including unsupported answers. Popup placement
// uses [Window.MapPoint] and [Window.ShowAtScreen] with [CapScreenCoords]
// or [Window.PlaceChild] with [CapChildPopupWindow].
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
// ([Window.Capabilities]); shared code reads [Caps] and [Traits] (OS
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
