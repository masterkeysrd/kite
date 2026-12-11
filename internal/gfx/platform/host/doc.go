// Package host selects and opens the native GFX windowing backend for the
// running OS and desktop session (Cocoa on macOS, Wayland/X11 on Linux,
// Win32 on Windows, canvas on js/wasm), and provides the default platform
// Traits for the running environment.
//
// [Open] captures the process [Environment] once, resolves the app-level
// [Config] with the precedence explicit field > environment variable >
// auto-detect, and returns a [Host]. [Host.Resolve] is a pure function of one
// [SurfaceSpec] and the Host state that inherits app defaults and reports
// settings the OS ignores as warnings. Capabilities belong to each window, so
// the Host holds none: [Host.ResolveFor] and [Host.ResolveLive] take the
// capabilities of the one surface they judge and apply the capability
// fallbacks for it, and [Host.ResolveUnopened] checks a surface whose window
// does not exist yet. Live setters get the same checks and fallbacks as
// creation-time settings; an invalid live value becomes a warning and is
// ignored. [New] builds a Host
// from a [State] for tests without touching the process environment.
// [NewDriver] opens the GPU driver for the running OS (Metal or Vulkan on
// macOS, Vulkan on Linux, Direct3D 11 on Windows, WebGL2 in browsers) as a
// [SurfaceDriver] that opens one drawing surface per native window; its
// per-OS selection lives in the driver_<os>.go files. This
// package is the only place in the GFX stack that reads environment
// variables. Call OpenWindow and all window methods except Wake on the main
// UI thread, and keep that thread through Run.
package host
