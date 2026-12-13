// Package webgl renders GFX scenes on WebGL 2 canvases.
//
// # Threads
//
// The browser build is single-threaded: Go's wasm runtime runs every goroutine
// on the one JavaScript thread and they only interleave when one blocks or
// yields. The backend's GPU goroutine (internal/gfx/present) is still the only
// caller of every Driver and Surface method, so the GL calls of one frame never
// interleave with those of another and no lock is needed. There is no true
// parallelism and no OffscreenCanvas worker: a host goroutine and the GPU
// goroutine take turns on the same thread. Draw submits WebGL commands;
// Present returns nil because the browser composites the canvas.
package webgl
