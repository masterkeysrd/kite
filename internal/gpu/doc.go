// Package gpu is the internal rendering layer of the GFX port. It packs
// glyph and image definitions into pages per device. Drivers use the same
// [DeviceAtlas] for uploads and draw-time ID resolution. [Driver] and
// [Surface] are the contracts that the
// hardware drivers (Metal, Vulkan, Direct3D 11, WebGL2 under this directory)
// implement to draw a [backend.DisplayList].
//
// [DeviceAtlas] holds one device's texture placements and copies outstanding
// definitions until their first successful upload. Placements never move.
//
// The frame format itself, the [backend.Surface] interface and its standard
// recording implementation [backend.DisplayList], is public in gfx/backend.
// Drivers and the batcher read a list back with [backend.DisplayList.Items].
package gpu
