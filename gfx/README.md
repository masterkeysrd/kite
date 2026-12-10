# gfx

Package `gfx` is the GFX port of Kite: it draws Kite components in native windows, floating panels and browser canvases, filling every pixel itself with GPU rendering. A component describes a tree of widgets; the engine lays it out, draws it, and routes input to the elements in that tree. Terminal apps use the sibling [`term`](../term/) port; Kitex components, hooks and state packages are shared by both.

It runs on macOS (Metal, or Vulkan with `KITE_GFX_DRIVER=vulkan`), Linux (Wayland with X11 fallback, Vulkan), Windows (Win32 and Direct3D 11) and in browsers (WebGL2, built with `GOOS=js GOARCH=wasm`). See [Choose a platform](../docs/platforms/index.md) for the feature matrix and the `KITE_*` environment variables.

## Package layout

| Package | What lives there |
| --- | --- |
| `gfx` | The public API: `Run`, `NewApp`, the config structs, window and panel handles, Kitex tags such as `View` and `Button`, hooks, and the Kitex wrappers `ContextMenu`, `AppMenu` and `TitleBar`. |
| [`gfx/element`](element/) | Imperative widgets built on `core/dom`: `View`, `Text`, `Button`, `TextInput` and the rest. |
| [`gfx/style`](style/) | The sparse `Style` value, colors, units and media queries. |
| [`gfx/chrome`](chrome/) | Window chrome: menu bar, context menu and titlebar widgets, plus the renderer interfaces that decide how Kite-drawn chrome looks. |
| [`gfx/offscreen`](offscreen/) | Engines that draw into nothing or into your own driver, for snapshots and tests. |
| [`gfx/gfxtest`](gfxtest/) | A headless test harness with a recording driver and a fake platform. |

Behaviour such as popups, menus and window state lives in `internal/gfx/shell`; native hosts live under `internal/gfx/platform`. Application code never imports either.

## Opening windows

Settings are plain structs whose zero value is the default: `AppConfig`, `WindowConfig`, `PanelConfig` and `TrayConfig`. `Run` opens one window and `RunTray` a tray item with a floating panel. Both wrap `NewApp`, which coordinates any mix of windows, panels and trays on one event loop with `AddWindow`, `AddPanel` and `AddTray`. Nothing opens until `App.Run`, which owns the native event loop. On macOS, call it on the main OS thread.

```go
package main

import (
	"context"
	"log"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// NotesStyle holds the styles of Notes.
type NotesStyle struct {
	Page, Body style.Style
}

var notesStyle = NotesStyle{
	Page: style.S().
		Width(style.Pct(100)).
		Height(style.Pct(100)),

	Body: style.S().Padding(16),
}

// Notes is the content of the main window.
var Notes = kitex.FC("Notes", func(_ kitex.NoProps) kitex.Node {
	s := notesStyle
	win := gfx.UseWindow()
	maximized := gfx.UseWindowState(func(st gfx.WindowState) bool {
		return st.Maximized
	})

	label := "Maximize"
	if maximized {
		label = "Restore"
	}

	toggle := func() {
		win.ToggleMaximize()
	}

	rowMenu := menu.New(
		menu.Item{ID: "copy", Label: "Copy", Shortcut: "Cmd+C"},
		menu.Separator(),
		menu.Item{ID: "delete", Label: "Delete"},
	)

	return gfx.View.Style(s.Page,
		gfx.TitleBar.Props(gfx.TitleBarProps{Title: "Notes"}),
		gfx.ContextMenu.Props(gfx.ContextMenuProps{Menu: rowMenu},
			gfx.View.Style(s.Body,
				gfx.Button(gfx.ButtonProps{OnPress: toggle},
					kitex.Text(label),
				),
			),
		),
	)
})

func main() {
	app, err := gfx.NewApp(gfx.AppConfig{})
	if err != nil {
		log.Fatal(err)
	}

	win := app.AddWindow(gfx.WindowConfig{
		Title:    "Notes",
		Width:    640,
		Height:   480,
		TitleBar: gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay},
	})
	gfx.CreateRoot(win.Engine()).Render(Notes())

	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

The same code runs in a browser when built with `GOOS=js GOARCH=wasm`; the browser uses the first canvas, or the one named by `WindowConfig.CanvasID`. If you already have a DOM element rather than a Kitex tree, pass it to `Engine.Mount`.

## Window handles and state

`WindowHandle` and `PanelHandle` share one set of methods. `State` returns the `WindowState` in effect after capability fallbacks, and `Config` returns the values you requested. Setters such as `SetTitle`, `Maximize` and `StartDrag` return nothing, may be called from any goroutine and apply on the platform thread. `OnStateChange` reports every change, and `OnCloseRequested` can keep a window open or hide it instead. Inside components, `gfx.WindowOf` finds the handle from any node, and `gfx.UseWindow` and `gfx.UseWindowState` read it from a component.

## Window chrome

Menus and titlebars belong to the window rather than to its content. `WindowConfig` says who handles each slot (the OS or Kite), and a renderer from [`gfx/chrome`](chrome/) says what a Kite-handled slot looks like. The Kitex wrappers `gfx.ContextMenu`, `gfx.AppMenu` and `gfx.TitleBar` mount those slots in a component tree.

## Learn more

- [GFX quickstart](../docs/getting-started/gfx.md) and [Writing Kite code](../docs/getting-started/code-style.md)
- [Elements](../docs/gfx/elements.md), [styling and units](../docs/gfx/styling.md), [hooks](../docs/gfx/hooks.md)
- [Windows, fonts, and services](../docs/gfx/services.md) and [menus and tray](../docs/gfx/menus-and-tray.md)
- [Headless testing](../docs/gfx/testing.md)
- [Live examples](../examples/gfx/) and the [documentation site](https://masterkeysrd.github.io/kite/)
