// Package headless runs the GFX window protocol without a display server.
// A zero Config selects real time and no GPU. GPURecord lends lists to OnFrame
// during Draw on the renderer goroutine. Set Config.KeepLast for a saved copy.
// GPUOffscreen draws into textures and supports pixel capture. Tests can attach
// a Driver for simulated input, display ticks and bounded idle waits.
package headless
