//go:generate go run ../../../../internal/tools/gencabi -build "linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)" -out cabi_gen_linux.go

// Package x11 implements native Linux X11/Xlib windows and translates X11 input to Kite events.
//
// # Threads
//
// The polling thread requests and receives X Present NotifyMSC completions.
// Without Present, a one-shot timer uses the RandR rate.
// Resize does not wait for a frame. North-west bit gravity anchors the old
// pixels and the server fills exposed pixels with the theme canvas.
// Window.Present presents and completes on the renderer goroutine.
// The app calls native window operations on the thread that polls.
// BeginFrame and EndFrame of the window wrapper belong to the window's
// host goroutine. PollEvents reads the X connection and posts each window's
// events to the backend.Inbox it was created with, never to the app. Post never
// blocks and does not wake PollEvents.
//
// The platform calls XInitThreads before it opens the display, so Xlib locks the
// connection. That lets the Vulkan driver, on the GPU goroutine, use the
// display and window handle that NativeSurface returns for its WSI calls while
// the polling thread keeps reading events.
package x11
