// Package desktoptest tests desktop widgets without opening a window. Its
// in-memory driver records what the engine asks the GPU to draw, rather than
// reading pixels back from a GPU.
//
// Create an [Environment] with [New], then mount a DOM element or render a
// Kitex component. Input helpers flush the engine so assertions can inspect
// the resulting state immediately:
//
//	env := desktoptest.New(t, 320, 120)
//	field := element.TextInput("")
//	env.Mount(field)
//	field.Focus()
//	env.Play("notes", "<Backspace>")
//	desktoptest.Expect(t, field).ToHaveValue("note")
//
// Use [Environment.LastScene] to check draw order or glyph placement. For a
// visual diagnostic, [Environment.DumpSVG] represents the last frame as SVG.
package desktoptest
