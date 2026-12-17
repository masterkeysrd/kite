# gfxtest

Package `gfxtest` tests GFX widgets without opening a window. Its in-memory driver records what the engine asks the GPU to draw, rather than reading pixels back, so tests run on any operating system and in CI. The terminal counterpart is [`term/termtest`](../../term/termtest/).

Use `New` for an imperative tree or [`gfx/ui/uitest`](../ui/uitest/) for Kitex. Input helpers flush the engine, so assertions can inspect the resulting state immediately.

```go
func TestFieldEditing(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	field := element.TextInput("")
	env.Window.Body().AppendChild(field)
	env.Flush()

	field.Focus()
	env.Play("notes", "<Backspace>")

	domtest.Expect(t, field).ToHaveValue("note")
}
```

## What you can check

- **Input:** `Click`, `DoubleClick`, `MoveTo`, `DragAndDrop`, `Wheel`, and `Play` for typed text and special keys such as `<Backspace>`.
- **State:** `domtest.Expect` asserts IDs, text, values, disabled and focus state; `GetNodeByID` finds elements.
- **Frames:** `LastScene` returns the last recorded frame for draw-order and glyph-placement checks, and `DumpSVG` writes it as SVG, with embedded fonts, for a visual diagnostic.
- **Environment:** set `ScaleFactor`, `ColorScheme` and `AppMenu` on `gfxtest.Config.Headless` to configure the window.
- **Multi-surface apps:** `Driver` with `NewApp` opens windows, panels and trays on a simulated desktop that records them, with no native event loop.

## Learn more

- [GFX headless testing guide](../../docs/gfx/testing.md)
- [`gfx/backend/headless`](../backend/headless/), the backend this harness builds on
