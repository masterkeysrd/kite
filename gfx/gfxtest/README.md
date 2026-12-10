# gfxtest

Package `gfxtest` tests GFX widgets without opening a window. Its in-memory driver records what the engine asks the GPU to draw, rather than reading pixels back, so tests run on any operating system and in CI. The terminal counterpart is [`term/termtest`](../../term/termtest/).

Create an `Environment` with `New`, then mount a DOM element or render a Kitex component. Input helpers flush the engine, so assertions can inspect the resulting state immediately.

```go
package main

import (
	"context"
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func TestFieldEditing(t *testing.T) {
	env := gfxtest.New(t, 320, 120)
	field := element.TextInput("")
	env.Mount(field)

	field.Focus()
	env.Play("notes", "<Backspace>")

	gfxtest.Expect(t, field).ToHaveValue("note")
	_ = env.DumpSVG()
}

func TestWindowOpens(t *testing.T) {
	fake := gfxtest.NewFakePlatform()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fake)
	app.AddWindow(gfx.WindowConfig{Title: "Notes", Width: 200, Height: 100})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- app.Run(ctx)
	}()

	win := <-fake.Opened()
	if win.Title() != "Notes" {
		t.Errorf("window title = %q, want Notes", win.Title())
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}
```

## What you can check

- **Input:** `Click`, `DoubleClick`, `MoveTo`, `DragAndDrop`, `Wheel`, and `Play` for typed text and special keys such as `<Backspace>`.
- **State:** `Expect` asserts IDs, text, values, disabled and focus state; `GetNodeByID` finds elements.
- **Frames:** `LastScene` returns the last recorded frame for draw-order and glyph-placement checks, and `DumpSVG` writes it as SVG, with embedded fonts, for a visual diagnostic.
- **Environment:** options such as `WithScaleFactor`, `WithColorScheme`, `WithAppMenu` and `WithConfig` adjust the engine; the menu, tray and window-control hooks are simulated.
- **Multi-surface apps:** `FakePlatform` with `NewApp` opens windows, panels and trays on a fake host that records them, with no native event loop.

## Learn more

- [GFX headless testing guide](../../docs/gfx/testing.md)
- [`gfx/offscreen`](../offscreen/), the engine factory this harness builds on
