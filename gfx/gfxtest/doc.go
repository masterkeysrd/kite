// Package gfxtest drives the GFX runtime without opening a native window.
// Its recorder captures drawing commands rather than reading back pixels.
// Configure the offscreen window through [Config]. Input helpers flush the
// document loop before returning.
//
//	env := gfxtest.New(t, gfxtest.Config{})
//	field := element.TextInput("")
//	env.Window.Body().AppendChild(field)
//	env.Flush()
//	field.Focus()
//	env.Play("notes", "<Backspace>")
//	domtest.Expect(t, field).ToHaveValue("note")
//
// Use core/dom/domtest for shared queries, state checks and event spies.
// Use gfx/ui/uitest to render Kitex components. [Environment.LastScene]
// exposes draw order and glyph placement; [Environment.DumpSVG] represents
// the last frame as SVG.
//
// To test multi-surface apps without a native event loop, create a
// [FakePlatform] and build the app with [NewApp]. Windows, panels and trays
// open on the fake, which records them for assertions. Bind a memory tray
// to the next tray with [FakePlatform.BindTray].
package gfxtest
