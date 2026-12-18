// Package gfxtest drives the GFX runtime without opening a native window.
// [New] installs a [Recorder] by default to copy drawing commands, not pixels.
// [NewWindow] discards commands unless given a [Frames] observer. The renderer
// lends it each list during Record. Read the results after StepFrame returns.
// Configure the headless window through [Config]. Input helpers flush the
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
// In [New] the test goroutine owns the document and can access the DOM directly.
// [NewApp] runs independent loops on the headless backend. Use [NewDriver] and
// [Driver.Harness] for live queries and actions rather than direct DOM access.
package gfxtest
