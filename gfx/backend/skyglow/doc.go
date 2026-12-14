// Package skyglow is the native GFX backend: it runs a Kite app in operating
// system windows on macOS, Windows and Linux (Wayland or X11), drawing with
// the platform's GPU driver (Metal or Vulkan on macOS, Vulkan on Linux,
// Direct3D 11 on Windows).
//
//	b, err := skyglow.New(skyglow.Config{})
//	app, err := gfx.NewApp(b, gfx.AppConfig{})
//
// The app owns the main thread and polls the backend: [Backend.PollEvents]
// waits for the OS and returns every window's events, and [Backend.Wake] ends
// a wait from any goroutine. Every other method is called on the thread that
// polls. Config holds what only the backend decides: the GPU driver and its
// validation layers, the Linux display server and the Wayland decorations.
//
// skyglow is the only backend package that reads the process environment.
// [New] captures it once and resolves Config against it: explicit Config
// values win over the KITE_GFX_DRIVER, KITE_VULKAN_VALIDATION,
// KITE_GFX_BACKEND and KITE_WAYLAND_DECOR variables, which win over
// auto-detection. An invalid explicit value is an error from [New]; an
// invalid variable becomes a warning ([Backend.Warnings]) and falls back to
// auto. [Backend.Start] opens the display and the GPU driver and fails with an
// error when either is unavailable. Windows opened on Linux inherit the
// resolved display server and decoration unless their own options set one.
//
// The per-OS code is split by file suffix: native_<os>.go selects and starts
// the platform, internal/gfx/present composes its windows with swapchains,
// driver_<os>.go opens the GPU driver and one drawing surface per window, and
// backend_select.go chooses between Wayland and X11. The shared frame glue
// lives in internal/gfx/present. On an OS without a native backend [New]
// succeeds and [Backend.Start] returns [ErrUnsupportedPlatform].
package skyglow
