---
title: Testing GFX apps
description: Drive a GFX app without a window using gfxtest, send clicks and keys, assert on elements, and inspect what the engine drew.
platforms: [GFX]
---

`gfx/gfxtest` runs the GFX runtime with an in-memory driver. It records what the runtime asks the GPU to draw instead of opening a window or reading pixels, so tests are fast and run on every operating system.

## A first test

Given a component with a name field and a greeting:

```go
var Greeter = kitex.FC("Greeter", func(kitex.NoProps) kitex.Node {
	name, setName := kitex.UseState("")
	return ui.Box(ui.BoxProps{},
		ui.TextInput(ui.TextInputProps{
			ID:              "name",
			AccessibleLabel: "Name",
			OnChange:        func(v string) { setName(v) },
		}),
		ui.Text(ui.TextProps{ID: "greeting"},
			kitex.Textf("Hello, %s", name()),
		),
	)
})
```

Use `gfx/ui/uitest` to render the component and `core/dom/domtest` to check its state.
The viewport is in logical pixels:

```go
func TestGreeter(t *testing.T) {
	env := uitest.Render(t, Greeter(), gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 320, Height: 120},
	})

	screen, user := env.Screen(), env.User()
	field := screen.GetByRole(dom.RoleTextbox, "Name")
	user.Type(field, "Ada")

	domtest.Expect(t, field).ToHaveValue("Ada").ToBeFocused()
	domtest.Expect(t, screen.GetByID("greeting")).ToHaveExactTextContent("Hello, Ada")
}
```

`uitest.Render` flushes the first frame and registers cleanup for the root and window. Every input helper flushes the engine afterwards, so assertions see the finished state.

## Mount a tree

| Method | Use it to |
| --- | --- |
| `env.Rerender(node)` | Update the Kitex tree in the same root |
| `env.Unmount()` | Remove the Kitex tree before test cleanup |
| `env.Window.Body().AppendChild(element)` | Append an imperative tree, then call `env.Flush()` |
| `env.Flush()` | Process pending work after a change you made outside the helpers |
| `env.Resize(w, h, scale)` | Change the viewport and scale factor |

For imperative elements use `env := gfxtest.New(t, gfxtest.Config{})` without Kitex.
The test goroutine owns this document. Read and change the DOM directly, then
step the loop with `env.Flush()` or a user action. This creates an 800×600 [`gfx/backend/headless`](services.md#where-a-gfx-app-runs) window
with an in-memory recorder. Set `cfg.Headless.ScaleFactor = 2` for twice the density
or `cfg.Headless.Clipboard` to supply your own clipboard. To mount Kitex after
configuring a live environment, use `h := uitest.Mount(t, env, node)` once and
`h.Rerender(next)` for subsequent updates.

## Test clipboard access

`gfxtest.NewWindow` and `gfxtest.New` install a private [memory clipboard](../platforms/clipboard.md).
Use `win.Clipboard()` or `env.Window.Clipboard()` to seed it and inspect writes:

```go
board := env.Window.Clipboard()
board.SeedText("notes")
```

To test the W3C permission policy, set `WindowConfig.App.StrictClipboard` and freeze the
clock with `WindowConfig.Start`. Give the window focus with `env.SetActive(true)`; user
input from `env.User()` counts as a gesture, and `env.Window.Driver.Advance(d)` moves the
clock past the five second activation window.

With `gfxtest.NewApp`, use `driver.Clipboard()` after creating the app. All
windows and panels on that simulated desktop share it, not the OS clipboard.
The accessors return nil if you supplied `WindowConfig.Clipboard` or
`gfx.AppConfig.Clipboard`, even when your provider is itself a `*clipboard.Memory`.
To test a stepped host without clipboard support, set `WindowConfig.NoClipboard`
and leave `Clipboard` nil. The window accessor then returns nil too.

## Send input

Prefer `screen, user := env.Screen(), env.User()` in either harness. Look up by
`GetByRole(role, name)`, `GetByLabelText`, `GetByText`, then `GetByID`. Each has
`Query` (nil), `Get` (required), `Find` (context first) and `All` forms. The
screen searches overlays too. `screen.Within(el)` scopes the same queries.

`user.Click(el)`, `DoubleClick`, `ContextClick`, `Hover` and `Type(el, text)`
hit-test the center and fail for covered or disabled targets. `TryClick` returns
the error. `user.Keyboard("{Ctrl>}a{/Ctrl}")` holds and releases Control;
`user.Tab()` advances focus. Actions settle tasks, microtasks and rendering.
Manually stepped hosts sample ongoing animation on the next frame.

Use coordinate input only as a low-level escape hatch for positional tests:

| Method | Sends |
| --- | --- |
| `env.Click(x, y)` | Press and release the left button at a point |
| `env.DoubleClick(x, y)` | Two quick clicks, for example to select a word |
| `env.MoveTo(x, y)` | Move the pointer, to test `Hover` styles |
| `env.DragAndDrop(x, y, x2, y2)` | Press, move, and release |
| `env.Wheel(x, y, dx, dy)` | Scroll at a point |
| `env.Play(actions...)` | Type text, or send key chords |

Coordinates are logical pixels in window space.

`Play` treats an ordinary string as typed text and a string in angle brackets as a chord: `env.Play("notes", "<Backspace>", "<Cmd+a>")`. It fails the test on an unknown key or modifier.

## Assert on elements

`domtest.Expect(t, node)` starts a chain. Each method reports a failure and returns the assertion, so calls can be chained:

| Method | Checks |
| --- | --- |
| `ToHaveID(id)` | The element's ID |
| `ToHaveTextContent(text)` | A substring of the subtree text |
| `ToHaveExactTextContent(text)` | The entire subtree text |
| `ToBeInTheDocument()` | The node is connected |
| `ToBeVisible()` | A connected, non-hidden box intersects the viewport |
| `ToHaveAccessibleName(name)` | The computed accessible name |
| `ToHaveValue(v)` | The exact value of a `dom.FormControl` such as `TextInput` |
| `ToHaveValueContaining(text)` | A substring of a string-valued control |
| `ToBeDisabled(want)` | Read-only disabled state from `dom.DisabledState` |
| `ToBeFocused()` / `ToNotBeFocused()` | Focus in the owning document |
| `ToBeChecked(want)` | Checked state from `dom.Checkable`, independent of the form value |
| `ToHaveRole(role)` | Explicit or implicit role |
| `ToHaveAccessibleDescription(want)` | `aria-describedby`, then `aria-description` |
| `ToBeExpanded()` / `ToBeCollapsed()` | `aria-expanded` is true / false |
| `ToBeSelected()` / `ToBePressed()` / `ToBeMixed()` | `aria-selected`, `aria-pressed` true; `aria-checked` mixed |
| `ToBeEnabled()` / `ToBeBusy()` | Not disabled; `aria-busy` is true |
| `ToHaveValueNow(want)` | `aria-valuenow` |
| `ToHaveClass(class)` | The entire class string |
| `ToHaveChildCount(n)` / `ToHaveChildrenText(texts)` | Direct public children in order |

`env.GetNodeByID(id)` returns the first element with that ID, or `nil`. Prefer
roles and names to test-specific IDs. `Expect` stops immediately on a nil node;
`domtest.ExpectNone(t, node)` reports an unexpected match without stopping the test.

Use `env.QueryByText(text)` for an optional match, `env.GetByText(t, text)` for a
required one, or `env.FindByText(ctx, text)` to flush and retry. The `ByTextMatch`
variants take a regular expression. `domtest.SpyEvents(t, target, kind)` records
events until cleanup.

## Check contrast

Import `github.com/masterkeysrd/kite/core/color` for WCAG 2 thresholds. After a flush,
`Contrast` compares the resolved text colour with the recorded background at the centre of
the content box. `BackgroundColor` returns that same composite for comparing two states.
Both account for borders, clips and group opacity. A shadow, image, backdrop filter,
non-normal blend or incomplete opacity at the sample point makes the result unknown.

```go
func TestLabelContrast(t *testing.T) {
    env := gfxtest.New(t, gfxtest.Config{})
    label := element.Box("Ready").Style(style.S().Color(style.Black).Background(style.White))
    env.Window.Body().AppendChild(label)
    env.Flush()

    ratio, ok := env.Contrast(label)
    if !ok || ratio < color.LevelAA.Min(color.TextNormal) {
        t.Errorf("label contrast = %g, known = %t", ratio, ok)
    }
}
```

## Inspect what was drawn

Use `env.PaintOf(el).Background` to read the element's painted fill before layer
compositing, even when two elements share bounds. `env.Canvas().Background` reads
the initial viewport fill. `env.LastScene().DocumentRects()` excludes that fill;
`scene.RectFor(cmd)` resolves a rectangle command when testing draw order.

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

A scene holds the viewport, scale factor, draw commands (each carrying its clip and layer), quads, shadows, glyphs, images, and the clip and layer tables (`Clips`, `Layers`, `LayerChain`), plus `CommandCount`. `CanvasColor()` reads back the canvas rectangle the engine paints first.

`env.FrameCount()` counts frames. `env.AtlasUploadCount()` counts distinct texture IDs
recorded by the environment, not GPU writes. Look up `glyph.Texture` or `image.Texture`
in `env.Definitions()` for the immutable pixels, including those defined in earlier frames.
`Recorder.Definitions()` provides the same lookup for a standalone recorder.

When a drawing assertion fails, call `env.DumpSVG()`. It returns the last frame as an SVG string you can write to a file and open in a browser:

```go
if err := os.WriteFile("frame.svg", []byte(env.DumpSVG()), 0o644); err != nil {
	t.Fatal(err)
}
```

From the repository root, `go run ./examples/gfx/dashboard -out preview.svg` produces the same kind of snapshot for a full example app.

## Test menus, trays, and floating panels

```go
user := env.User()
user.ContextClick(env.Screen().GetByID("context-zone"))
user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, "Save"))
domtest.ExpectNone(t, env.QueryContextMenu())
```

Kite-drawn overlays and popup windows use their actual DOM and normal hit-testing.
Only OS-drawn menus skip the pointer hit-test: the harness projects a read-only
snapshot with names, states and submenus. Clicking an enabled action uses the
selection callback; disabled items reject the click and leave the menu open.

For managed popup windows call `fp.EnablePopupWindows()` before opening, then use
`live := fp.Harness(win)` with `live.Screen()`, `live.User()` and the same menu
queries. The fake backend accepts native context menus. `fp.HostAppMenu()` enables
native application menus. Live queries run on the owning document loop; pass the
results to the user driver rather than reading DOM state outside a document task.

Only the harness waits. Live user actions and `fp.WaitForIdle()` wait on passive
activity signals for the app pump, callback queue, platform commands, GPU work and every
window, panel and popup loop. Posted work invalidates an idle observation. A
two-second timeout names each busy loop and its current task. No observer is installed by default;
production loops do not wait for one another or change their scheduling.

`gfxtest.New` attaches the overlay context menu fallback and supplies a memory tray.
Use `cfg.Headless.Tray` for a custom tray or `cfg.NoTray = true` to omit the default.
Pass `env.App.TrayHandle` to components as a prop. For more items, keep the handle
returned by `env.App.RegisterTray(mem)` for each memory tray. Registration dispatches
`traychange` without replacing the configured handle.
`gfxtest.NewTrayPanel(t, cfg)` starts hidden.

| Method | Use it to |
| --- | --- |
| `env.Tray()` | Access the auto-wired `*tray.MemoryTray` (icon, title, tooltip, menu) |
| `env.ClickTray(ev)` | Simulate a left/right/middle tray click with optional screen anchor and flush |
| `env.AppMenu()` / `env.QueryAppMenu()` | Require a displayed bar or return its root or nil |
| `env.RegisteredAppMenu()` | Inspect the registered model independently of presentation |
| `env.TrayMenu()` | Query the memory tray's menu as a native menu projection |
| `env.ShowContextMenu(m, x, y)` | Open a context menu at `(x, y)` and flush |
| `env.ContextMenu()` | Require the open menu; `Origin` holds its anchor |
| `env.QueryContextMenu()` | Return the open menu root or nil |
| `env.Visible()` / `env.SetVisible(v)` | Inspect or toggle window/panel visibility (driving `WindowState.Visible`) |
| `env.SetAppMenuHosted(hosted)` | Simulate the resolved application menu presentation: `true` is `PresentNative` (the OS bar shows it, `ui.AppMenu` renders nothing), `false` is `PresentManaged` |
| `env.AppMenuHosted()` | Report whether the simulated OS bar shows the application menu |
| `cfg.Headless.Traits` | Run with explicit platform Traits, for example `MenuBarAltKeys` to test Alt / F10 menu bar keys |
| `env.SetAutoHeight(v)` | Enable auto-height root layout behavior for panel tests |
| `env.MeasureContentHeight(w)` | Measure the laid-out content height of the mounted root at width `w` |

## Test window controls, opacity, and accessibility

The headless environment simulates the host-side window state that custom titlebars, whole-window opacity, and OS accessibility signals depend on, so `ui.TitleBar`, `ui.UseWindowState`, and `style.Q().ReducedTransparency()` rules can be exercised without a physical window:

| Method | Use it to |
| --- | --- |
| `env.Maximized()` / `env.SetMaximized(v)` | Inspect or flip the simulated maximize state (driving `WindowState.Display`) |
| `env.Minimized()` | Check whether a caption button or control requested minimize |
| `env.ControlsOnLeft()` / `env.SafeInset()` | Inspect the simulated caption-button placement and content-area insets |
| `env.TitleBar()` / `env.SetTitleBar(cfg)` | Inspect or set the resolved titlebar (area and controls presentation) a backend would report; mounted `ui.TitleBar` slots follow it |
| `env.SetActive(v)` | Simulate the window gaining or losing focus (titlebars dim while inactive) |
| `env.ControlRegions()` | Read the window control rectangles the titlebar published for OS hit testing |
| `env.DragCount()` / `env.LastResizeEdge()` | Assert drag-to-move and edge-resize interactions from a titlebar |
| `env.CloseRequested()` / `env.WindowMenuCalls()` | Assert `Close()` and `ShowWindowMenu(x, y)` invocations |
| `env.Opacity()` / `env.SetOpacity(v)` | Inspect or update whole-window opacity (clamped to `[0, 1]`, driving `WindowState.Opacity`) |
| `env.ClientOpacityActive()` / `env.SetNativeOpacitySupported(v)` | Toggle native opacity simulation and check the client-side scene-alpha fallback path |
| `env.NativeTransparency()` | Read the opacity value last applied by the simulated native window |
| `env.ReducedTransparency()` / `env.SetReducedTransparency(v)` | Inspect or flip the simulated OS reduce-transparency flag (driving `UseTheme` and `style.Q().ReducedTransparency()`) |

## Test multi-surface apps on headless

`gfxtest.NewApp` runs real document loops. Use the driver for OS events and
`fp.Harness(win)` for queries and actions. Direct DOM access belongs in a task
on the owning loop, not on the test goroutine.

```go
fp := gfxtest.NewDriver()
mem := tray.NewMemoryTray()
fp.BindTray(mem) // the next tray the app opens

app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
handle := app.CreateWindow(gfx.WindowConfig{Title: "Main"})

app.OnStart(func(ctx context.Context) error {
    _, err := handle.Open().Await(ctx)
    return err
})
app.CreateTray(gfx.TrayConfig{Title: "Mini"})

go app.Run(ctx)
win := <-fp.Opened() // *headless.Window
```

| Helper | Purpose |
| --- | --- |
| `gfxtest.NewDriver()` | In-memory platform that records every window, panel and tray the app opens |
| `gfxtest.NewApp(t, cfg, fp)` | `*gfx.App` whose surfaces open on `fp` with a no-op GPU |
| `fp.Opened()` / `fp.Windows()` / `fp.Trays()` | Observe opened surfaces in order |
| `fp.BindTray(t)` | Use your own `*tray.MemoryTray` for the next tray the app opens |
| `fp.HostAppMenu()` | Report an OS-hosted application menu (like the macOS menu bar) and record it |
| `fp.AppMenuHostAbsent()` / `headless.Window.SetAppMenuHost(bool)` | Windows that can hand their menu to the OS but start without a host; start and stop the host while the app runs, as KDE's Global Menu registrar does |
| `fp.NoWindowManagement()` / `fp.NoWindowManagementIn(title)` | Windows that cannot be sized, maximized, minimized or focused, for every window or only those with the title |
| `fp.NativeOpacityIn(title)` | Windows with that title apply opacity natively; the others fade client-side |
| `headless.Window` accessors | `Title`, `Panel`, `Frameless`, `Resizable`, `Dimensions`, `Visible`, `Pinned`, `Anchor`, `AppMenu`, `Closed`; `Resize` and `RequestClose` drive the app as the OS would |

After external changes, call `fp.WaitForIdle()` before asserting state. The driver
waits for immediate work, not future timers. Wait on an event for future work.

## Capture without a test harness

Pass `headless.New(headless.Config{})` to `gfx.New` to run without a display or GPU.
`GPUNone` is the default. `GPURecord` counts draws and tracks atlas uploads.
`headless.Config.OnFrame` receives a window and its borrowed, read-only list on
the renderer goroutine during each draw. Copy anything you keep before returning.
Set `KeepLast: true` to save a copy per window for `Window.LastList`; otherwise
it returns nil. `GPUOffscreen` needs a GPU and enables pixel capture.

`gfxtest.NewWindow` discards lists unless you supply `WindowConfig.Frames`.
Its `Record` method runs on the renderer goroutine with the same borrowing rules.
Do not access the document there. `StepFrame` waits for the renderer, so you can
read observer results on the test goroutine after the step. `gfxtest.New` installs
a copying `gfxtest.Recorder` by default for scene and SVG assertions.

To control an app directly, pass `d := headless.NewDriver(headless.DriverConfig{})`
in `headless.Config.Driver` and call `app.ObserveLoops(d.Observer(nil))` before
`Run`. After startup, `d.Settle()` waits for document loops, the app callbacks,
the platform pump, pending commands and the renderer. A two-second timeout
reports busy resources and the current loop tasks. `d.WaitForIdle(limit)` sets
a different bound. `gfxtest.NewApp` installs this observer automatically.

Set `DriverConfig.Start` to freeze animation time and call `d.Advance(delta)`
to move it. With `ManualTicks`, call `d.Tick()` to supply a display refresh.
Use `testing/synctest` for Go timers, not for settling.

Use `gfx.AppConfig{Fonts: gfx.NewFontRegistry()}` for embedded fonts. Create a
window, render its contents, and await `win.Open()` and `win.Capture()` from
`OnStart`, not the window loop. `frame.List` and `frame.SVG()` represent a fresh
paint, not a cached frame. `frame.Image` is nil without `backend.CapCapture`.
Native surfaces include overlays. A visible overlay popup records only its own
content at the local origin. Closed or destroyed surfaces and hidden or detached
overlay popups reject capture.

## Test logic without a renderer

Hooks and state logic that don't draw can use `kitex/kitextest`, which has no port at all. Put shared logic in port-free Kitex functions, as in [Choose a platform](../platforms/index.md#share-logic-write-a-view-per-port), and test it there. Use `gfxtest` for what only the GFX port can show: input, focus, layout, and painted output.

Run every test with a timeout so a hung engine fails cleanly: `go test -timeout 30s ./...`.
