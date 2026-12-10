// Package gfxtest tests GFX widgets without opening a window. Its
// in-memory driver records what the engine asks the GPU to draw, rather than
// reading pixels back from a GPU.
//
// Create an [Environment] with [New], then mount a DOM element or render a
// Kitex component. Input helpers flush the engine so assertions can inspect
// the resulting state immediately:
//
//	env := gfxtest.New(t, 320, 120)
//	field := element.TextInput("")
//	env.Mount(field)
//	field.Focus()
//	env.Play("notes", "<Backspace>")
//	gfxtest.Expect(t, field).ToHaveValue("note")
//
// Use [Environment.LastScene] to check draw order or glyph placement. For a
// visual diagnostic, [Environment.DumpSVG] represents the last frame as SVG.
//
// To test multi-surface apps without a native event loop, build them with
// [NewApp] and an [AppBackends] that supplies a fake platform, GPU driver and
// surface factory; bind a [tray.MemoryTray] to a tray item with [AddTray] or
// to a [gfx.TrayPanel] host with [TrayPanel]. These injection points are
// deliberately absent from the public gfx configuration structs.
package gfxtest
