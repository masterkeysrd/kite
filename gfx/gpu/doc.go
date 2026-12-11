// Package gpu is the public GPU contract of the GFX port: the [Driver] and
// [Surface] interfaces a backend implements, the ordered [Scene] of 2D draw
// commands the painter records, and the texture [AtlasUpload] data a driver
// consumes.
//
// A backend supplies one shared [Driver] per app and one [Surface] per window.
// The hardware drivers (Metal, Vulkan, Direct3D 11, WebGL2) and the batching
// helpers live under internal/gpu and implement these interfaces; this package
// imports nothing internal so third-party backends can depend on it.
package gpu
