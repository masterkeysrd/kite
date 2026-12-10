---
title: Testing GFX apps
description: Drive a GFX app without a window using gfxtest, send clicks and keys, assert on elements, and inspect what the engine drew.
platforms: [GFX]
---

`gfx/gfxtest` runs the GFX engine with an in-memory driver. It records what the engine asks the GPU to draw instead of opening a window or reading pixels, so tests are fast and run on every operating system.

## A first test

Given a component with a name field and a greeting:

```go
var Greeter = kitex.FC("Greeter", func(kitex.NoProps) kitex.Node {
	name, setName := kitex.UseState("")
	return gfx.View(gfx.ViewProps{},
		gfx.TextInput(gfx.TextInputProps{
			ID:              "name",
			AccessibleLabel: "Name",
			OnChange:        func(v string) { setName(v) },
		}),
		gfx.Text(gfx.TextProps{ID: "greeting"},
			kitex.Textf("Hello, %s", name()),
		),
	)
})
```

Create an environment with a viewport in logical pixels, render the component, focus the field, and type:

```go
func TestGreeter(t *testing.T) {
	env := gfxtest.New(t, 320, 120)
	env.Render(Greeter())

	field := env.GetNodeByID("name")
	bounds, ok := field.GetBoundingClientRect()
	if !ok {
		t.Fatal("name field has no layout")
	}
	env.Click(bounds.Origin.X+4, bounds.Origin.Y+4)
	env.Play("Ada")

	gfxtest.Expect(t, field).ToHaveValue("Ada").ToBeFocused()
	gfxtest.Expect(t, env.GetNodeByID("greeting")).ToHaveTextContent("Hello, Ada")
}
```

`gfxtest.New` registers cleanup with `t`, so there is nothing to close. Every input helper flushes the engine afterwards, so assertions see the finished state.

## Mount a tree

| Method | Use it to |
| --- | --- |
| `env.Render(node)` | Mount a Kitex node, or re-render it with new props |
| `env.Mount(element)` | Mount an imperative `gfx/element` tree instead |
| `env.Flush()` | Process pending work after a change you made outside the helpers |
| `env.Resize(w, h, scale)` | Change the viewport and scale factor |

`gfxtest.New(t, w, h, opts...)` builds its engine with `gfx.Custom` and accepts engine options. `gfxtest.WithScaleFactor(2)` renders at twice the density, and `gfx.WithClipboard(fake)` supplies a fake clipboard.

## Send input

| Method | Sends |
| --- | --- |
| `env.Click(x, y)` | Press and release the left button at a point |
| `env.DoubleClick(x, y)` | Two quick clicks, for example to select a word |
| `env.MoveTo(x, y)` | Move the pointer, to test `Hover` styles |
| `env.DragAndDrop(x, y, x2, y2)` | Press, move, and release |
| `env.Wheel(x, y, dx, dy)` | Scroll at a point |
| `env.Play(actions...)` | Type text, or send key chords |

Coordinates are logical pixels in window space. Find an element's position with `GetBoundingClientRect()` and click inside it, as in the first test.

`Play` treats an ordinary string as typed text and a string in angle brackets as a chord: `env.Play("notes", "<Backspace>", "<Cmd+a>")`. It fails the test on an unknown key or modifier.

## Assert on elements

`gfxtest.Expect(t, node)` starts a chain. Each method reports a failure and returns the assertion, so calls can be chained:

| Method | Checks |
| --- | --- |
| `ToHaveID(id)` | The element's ID |
| `ToHaveTextContent(text)` | The text of the node and its descendants |
| `ToHaveValue(v)` | The value of a form control such as `TextInput` |
| `ToBeDisabled(want)` | Whether a disableable element is disabled |
| `ToBeFocused()` | That the node holds focus |

`env.GetNodeByID(id)` returns the first element with that ID, or `nil`. Give elements an `ID` when a test needs to find them. `Expect` fails the test immediately on a nil node instead of panicking.

## Inspect what was drawn

An element can exist in the DOM and still be clipped, covered, or drawn with the wrong style. `env.LastScene()` returns the most recent frame:

```go
scene := env.LastScene()
if len(scene.Shadows) == 0 {
	t.Error("card shadow missing")
}
if len(scene.Glyphs) == 0 {
	t.Error("no text was drawn")
}
```

A scene holds the viewport, scale factor, clear color, draw commands, quads, shadows, glyphs, images, and clips, plus `CommandCount`. `env.FrameCount()` and `env.AtlasUploadCount()` count frames and texture uploads, which is useful for checking that an idle app doesn't redraw.

When a drawing assertion fails, call `env.DumpSVG()`. It returns the last frame as an SVG string you can write to a file and open in a browser:

```go
if err := os.WriteFile("frame.svg", []byte(env.DumpSVG()), 0o644); err != nil {
	t.Fatal(err)
}
```

From the repository root, `go run ./examples/gfx/dashboard -out preview.svg` produces the same kind of snapshot for a full example app.

## Test menus, trays, and floating panels

`gfxtest.New` automatically wires an in-memory `tray.MemoryTray` (override with `gfx.WithTray(...)`) and attaches Kite's overlay context menu fallback (`gfx.AttachContextMenuFallback`). For tray-panel components that start hidden, create the environment with `gfxtest.NewTrayPanel(t, w, h, opts...)`.

| Method | Use it to |
| --- | --- |
| `env.Tray()` | Access the auto-wired `*tray.MemoryTray` (icon, title, tooltip, menu) |
| `env.ClickTray(ev)` | Simulate a left/right/middle tray click with optional screen anchor and flush |
| `env.AppMenu()` | Inspect the engine's current application menu snapshot |
| `env.ShowContextMenu(m, x, y)` | Open a context menu at `(x, y)` and flush |
| `env.ContextMenu()` | Inspect the active fallback context menu, origin, and open flag |
| `env.TriggerMenu(id)` | Trigger an enabled item by ID (context menu first, then application menu) and flush |
| `env.Visible()` / `env.SetVisible(v)` | Inspect or toggle window/panel visibility (driving `gfx.UseVisible()`) |
| `env.SetAppMenuHosted(hosted)` | Simulate external OS `AppMenu` hosting (driving `gfx.UseAppMenuHosted()`) |
| `env.SetAutoHeight(v)` | Enable auto-height root layout behavior for panel tests |
| `env.MeasureContentHeight(w)` | Measure the laid-out content height of the mounted root at width `w` |

If you build a standalone `gfx.Headless` or `gfx.Custom` host outside `gfxtest` and want Kite's built-in context menu overlay, call `gfx.AttachContextMenuFallback(eng)` once after `gfx.New`.

## Test window controls, opacity, and accessibility

The headless environment simulates the host-side window state that custom titlebars, whole-window opacity, and OS accessibility signals depend on, so `gfx.UseWindowControls()`, `gfx.UseWindowOpacity()`, and `style.Q().ReducedTransparency()` rules can be exercised without a physical window:

| Method | Use it to |
| --- | --- |
| `env.Maximized()` / `env.SetMaximized(v)` | Inspect or flip the simulated maximize state (driving `UseWindowControls`) |
| `env.Minimized()` | Check whether a caption button or control requested minimize |
| `env.ControlsOnLeft()` / `env.SafeInset()` | Inspect the simulated caption-button placement and content-area insets |
| `env.CustomTitleBar()` / `env.SetCustomTitleBar(v)` | Inspect or flip the simulated custom-titlebar chrome state |
| `env.DragCount()` / `env.LastResizeEdge()` | Assert drag-to-move and edge-resize interactions from `WindowControls` |
| `env.CloseRequested()` / `env.WindowMenuCalls()` | Assert `Close()` and `ShowWindowMenu(x, y)` invocations |
| `env.Opacity()` / `env.SetOpacity(v)` | Inspect or update whole-window opacity (clamped to `[0, 1]`, driving `UseWindowOpacity`) |
| `env.ClientOpacityActive()` / `env.SetNativeOpacitySupported(v)` | Toggle native opacity simulation and check the client-side scene-alpha fallback path |
| `env.NativeOpacity()` | Read the opacity value last applied by the simulated native window |
| `env.ReducedTransparency()` / `env.SetReducedTransparency(v)` | Inspect or flip the simulated OS reduce-transparency flag (driving `UseTheme` and `style.Q().ReducedTransparency()`) |

## Test multi-surface apps with a fake platform

`gfx.AppConfig`, `gfx.TrayConfig` and `gfx.TrayPanelConfig` have no fields for fake backends. Build the app through `gfxtest` instead, which swaps in your own native event loop, GPU driver and tray:

```go
app := gfxtest.NewApp(gfx.AppConfig{}, gfxtest.AppBackends{
	Platform: fakePlatform, // implements gfxtest.PlatformApp
})
app.AddWindow(gfx.WindowConfig{Title: "Main"})
mem := tray.NewMemoryTray()
gfxtest.AddTray(app, gfx.TrayConfig{Title: "Mini"}, mem)
```

| Helper | Purpose |
| --- | --- |
| `gfxtest.NewApp(cfg, AppBackends{Platform, Driver, SurfaceFactory})` | `*gfx.App` running on a fake platform, driver and surfaces |
| `gfxtest.AddTray(app, cfg, tray.Tray)` | Tray item backed by a `*tray.MemoryTray` instead of the OS tray |
| `gfxtest.TrayPanel(cfg, TrayPanelBackends{Platform, Tray})` | `gfx.TrayPanel` host with a fake platform and tray |

## Test logic without a renderer

Hooks and state logic that don't draw can use `kitex/kitextest`, which has no port at all. Put shared logic in port-free Kitex functions, as in [Choose a platform](../platforms/index.md#share-logic-write-a-view-per-port), and test it there. Use `gfxtest` for what only the GFX port can show: input, focus, layout, and painted output.

Run every test with a timeout so a hung engine fails cleanly: `go test -timeout 30s ./...`.
