// Package skyglow is the native GFX backend: it runs a Kite app in operating
// system windows on macOS, Windows and Linux (Wayland or X11), drawing with
// the platform's GPU driver.
//
//	b, err := skyglow.New(skyglow.Config{})
//	app, err := gfx.NewApp(b, gfx.AppConfig{})
//
// The app owns the main thread and polls the backend: [Backend.PollEvents]
// waits for the OS and returns every window's events, and [Backend.Wake] ends
// a wait from any goroutine. Every other method is called on the thread that
// polls. Config holds what only the backend decides: the GPU driver, the Linux
// display server and decorations. [New] captures the process environment and
// resolves Config against it: explicit Config values win over KITE_*
// environment variables, which win over auto-detection. [Backend.Start] opens
// the display and the GPU driver and fails with an error when either is
// unavailable.
package skyglow
