// Package web hosts GFX windows on browser canvases. Page visibility supplies
// occlusion; fullscreen is reported for the canvas that owns fullscreen.
//
// # Threads
//
// The browser has one JavaScript thread and Go's wasm runtime runs all
// goroutines on it, so the main loop, every window's host goroutine and the GPU
// goroutine only interleave when one of them blocks or yields. The roles still
// stay separate. Each canvas posts its DOM events (pointer, keyboard, resize,
// focus, visibility, close) to the backend.Inbox its window was created with,
// from the JavaScript callbacks, and nothing is queued for PollEvents, which
// returns only app events. Post never blocks. The WebGL driver draws on the
// canvas from the GPU goroutine. Window.Present completes the frame on
// that goroutine; the browser handles display. The shared canvas
// requestAnimationFrame callback delivers ticks only while visible and armed.
package web
