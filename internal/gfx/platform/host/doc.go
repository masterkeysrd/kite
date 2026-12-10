// Package host selects and opens the native GFX windowing backend for the
// running OS and desktop session (Cocoa on macOS, Wayland/X11 on Linux,
// Win32 on Windows, canvas on js/wasm), and provides the default platform
// Traits for the running environment. Call OpenWindow and all window methods
// except Wake on the main UI thread, and keep that thread through Run.
package host
