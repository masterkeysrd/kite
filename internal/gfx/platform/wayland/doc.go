//go:generate go run ../../../../internal/tools/genwayland
//go:generate go run ../../../../internal/tools/gencabi -build "linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)" -out cabi_gen_linux.go

// Package wayland implements native Linux Wayland windows via libwayland-client.so.0 and xdg-shell.
//
// # Threads
//
// The app calls every App and Window method on the thread that polls, except
// BeginFrame and EndFrame of the window wrapper, which belong to the window's
// host goroutine. PollEvents dispatches the default event queue and posts each
// window's events to the backend.Inbox it was created with, never to the app.
// Post never blocks and does not wake PollEvents.
//
// A surface can take a buffer only while it has a role and has acked its first
// configure. Window.OnReadyChange tells the window wrapper when that starts or
// stops, so its GPU goroutine drops frames meanwhile; the wrapper posts
// backend.RawExposeEvent when the surface becomes ready so the host redraws.
//
// The Vulkan driver presents from the GPU goroutine through the wl_display and
// wl_surface that NativeSurface returns. Its WSI works on a proxy wrapper with
// a queue of its own, so the polling thread keeps dispatching the default queue
// without sharing a queue with it.
package wayland
