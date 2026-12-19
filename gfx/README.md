# gfx

Package `gfx` is the GFX port of Kite: it draws Kite components in native windows, floating panels and browser canvases, filling every pixel itself with GPU rendering. A component describes a tree of widgets; the engine lays it out, draws it, and routes input to the elements in that tree. Terminal apps use the sibling [`term`](../term/) port; Kitex components, hooks and state packages are shared by both.

It runs on macOS (Metal, or Vulkan with `skyglow.Config.Driver` or `KITE_GFX_DRIVER=vulkan`), Linux (Wayland with X11 fallback, Vulkan), Windows (Win32 and Direct3D 11) and in browsers (WebGL2, built with `GOOS=js GOARCH=wasm`). See [Choose a platform](../docs/platforms/index.md) for the feature matrix and the `KITE_*` environment variables.

## Package layout

| Package | What lives there |
| --- | --- |
| `gfx` | The runtime: `New`, configuration, windows, panels and trays. |
| [`gfx/ui`](ui/) | Kitex tags, props, hooks, `CreateRoot`, menu and titlebar adapters. |
| [`gfx/element`](element/) | Imperative widgets built on `core/dom`: `Box`, `Text`, `Button`, `TextInput` and the rest. |
| [`gfx/style`](style/) | The sparse `Style` value, colors, units and media queries. |
| [`gfx/chrome`](chrome/) | Window chrome: menu bar, context menu and titlebar widgets, plus the renderer interfaces that decide how Kite-drawn chrome looks. |
| [`gfx/backend`](backend/) | The backend contract, with [`skyglow`](backend/skyglow/) (native windows on macOS, Windows and Linux) and [`web`](backend/web/) (browser canvases). |
| [`gfx/backend/headless`](backend/headless/) | Runs windows without a display server, with optional GPU readback. |
| [`gfx/gfxtest`](gfxtest/) | A headless test harness with stepped documents and live apps. |

Behaviour such as popups, menus and window state lives in `internal/gfx/shell`; the OS windowing code lives under `internal/gfx/platform` and sits behind the `gfx/backend` contract. Use `gfx.HostOf(node)` on the document loop for services shared by windows, panels and popups.

## Opening windows

Settings are plain structs whose zero value is the default: `AppConfig`, `WindowConfig`, `PanelConfig` and `TrayConfig`. The program builds a backend and passes it to `New`, which coordinates any mix of windows, panels and trays on one event loop with `CreateWindow`, `AddPanel` and `AddTray`. Nothing opens until `App.Run`, which starts the backend, owns the event loop and closes the backend when it returns. On macOS, call it on the main OS thread.

```go
func main() {
	b, err := skyglow.New(skyglow.Config{})
	if err != nil {
		log.Fatal(err)
	}
	app, err := gfx.New(b, gfx.AppConfig{})
	if err != nil {
		log.Fatal(err)
	}

	win := app.CreateWindow(gfx.WindowConfig{
        Title: "Notes",
        Width: 640,
        Height: 480,
    })

	ui.CreateRoot(win.Body()).Render(Notes())

	app.OnStart(func(ctx context.Context) error {
        _, err := win.Open().Await(ctx)
        return err
    })

	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

The same code runs in a browser when built with `GOOS=js GOARCH=wasm` and given `web.New(web.Config{Canvas: "app"})` as the backend; the first window uses that canvas (or the first canvas of the page when `Canvas` is empty) and further windows get canvases the backend creates. If you have a DOM element instead of a Kitex tree, use `win.Post` to call `win.Body().AppendChild(el)` on the window loop.

## Window handles and state

`WindowHandle` and `PanelHandle` share one set of methods. `State` returns the `WindowState` in effect after capability fallbacks, and `Config` returns the values you requested. Setters such as `SetTitle`, `Maximize` and `StartDrag` return nothing, may be called from any goroutine and apply on the platform thread. `OnStateChange` reports every change, and `OnCloseRequested` can keep a window open or hide it instead. Inside components, `gfx.WindowOf` finds the handle from any node, and `ui.UseWindow` and `ui.UseWindowState` read it from a component.

## Window chrome

Menus and titlebars belong to the window rather than to its content. `WindowConfig` says who handles each slot (the OS or Kite), and a renderer from [`gfx/chrome`](chrome/) says what a Kite-handled slot looks like. The Kitex wrappers `ui.ContextMenu`, `ui.AppMenu` and `ui.TitleBar` mount those slots in a component tree.

## Examples

Run any example with `go run ./examples/gfx/<name>`.

- [`examples/gfx/widgets`](../examples/gfx/widgets/): the component gallery.
- [`examples/gfx/counter`](../examples/gfx/counter/): the smallest component.
- [`examples/gfx/capabilities`](../examples/gfx/capabilities/): windows, menus, tray, titlebars and backdrops.
- [`examples/gfx/todo`](../examples/gfx/todo/) and [`examples/gfx/dashboard`](../examples/gfx/dashboard/): larger apps.

## Learn more

- [GFX quickstart](../docs/getting-started/gfx.md) and [Writing Kite code](../docs/getting-started/code-style.md)
- [Elements](../docs/gfx/elements.md), [styling and units](../docs/gfx/styling.md), [hooks](../docs/gfx/hooks.md)
- [Windows, fonts, and services](../docs/gfx/services.md) and [menus and tray](../docs/gfx/menus-and-tray.md)
- [Headless testing](../docs/gfx/testing.md)
- [Live examples](../examples/gfx/) and the [documentation site](https://masterkeysrd.github.io/kite/)
