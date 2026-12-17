// Package headless runs the GFX window protocol without a display server.
// A zero Config selects real time and no GPU. GPURecord retains display lists;
// GPUOffscreen draws into textures and supports pixel capture. Tests can attach
// a Driver for simulated input, display ticks and bounded idle waits.
package headless
