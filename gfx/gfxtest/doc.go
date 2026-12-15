// Package gfxtest tests GFX widgets without opening a window. Its
// in-memory driver records what the engine asks the GPU to draw, rather than
// reading pixels back from a GPU. The environment steps the offscreen
// window's document loop explicitly.
//
// Create an [Environment] with [New], then mount a DOM element or render a
// Kitex component. Input helpers flush the engine so assertions can inspect
// the resulting state immediately:
//
//	env := gfxtest.New(t, 320, 120)
//	field := element.TextInput("")
//	env.Window.Body().AppendChild(field)
//	env.Flush()
//	field.Focus()
//	env.Play("notes", "<Backspace>")
//	gfxtest.Expect(t, field).ToHaveValue("note")
//
// Use [Environment.LastScene] to check draw order or glyph placement. For a
// visual diagnostic, [Environment.DumpSVG] represents the last frame as SVG.
//
// The engine is built by [offscreen.New]; use [Option] values such as
// [WithScaleFactor] or [WithConfig] to adjust its configuration.
//
// To test multi-surface apps without a native event loop, create a
// [FakePlatform] and build the app with [NewApp]. Windows, panels and trays
// open on the fake, which records them for assertions; bind a
// [tray.MemoryTray] to the next tray with [FakePlatform.BindTray]. The fake
// reaches the app through the platform host, not through the public gfx
// configuration structs.
package gfxtest
