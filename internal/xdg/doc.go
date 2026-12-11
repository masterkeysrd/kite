// Package xdg provides XDG base directories and Linux desktop integration.
//
// The package never reads the process environment. Callers capture the few
// variables it consults once into an [Env] and pass it in; inside the GFX
// stack that capture is done by internal/gfx/platform/host.
package xdg
