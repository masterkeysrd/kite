// Package apphook is the internal-only route through which test and headless
// harnesses inject fake platform, GPU and tray backends into [gfx.App],
// [gfx.TrayHandle] and the [gfx.TrayPanel] host without those hooks appearing
// in the public gfx configuration structs.
//
// The gfx package assigns [Bind] from an init function. Callers outside gfx
// (gfx/gfxtest, and the js/wasm capabilities example, which has no OS tray)
// invoke it right after construction and before Run. Public, typed wrappers
// live in gfx/gfxtest; prefer those over calling Bind directly.
package apphook
